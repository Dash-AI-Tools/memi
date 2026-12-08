// Package web is Memi's browser adapter: server-rendered pages (landing, auth,
// the app shell, collection settings, tokens, account) over core.
//
// Adding a page: write templates/<name>.html defining {{define "content"}} (and
// optionally "title"), then register a route in a *Routes method with one of
// the wrappers below and call a.render(w, r, http.StatusOK, "<name>.html", data).
//
//	a.page(pattern, h)            public; the viewer is loaded if signed in
//	a.user(pattern, h)            requires a signed-in user (redirects to /login)
//	a.coll(pattern, role, h)      requires membership of {slug} with at least role;
//	                              h receives the *core.Collection
package web

import (
	"context"
	"html/template"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Dash-AI-Tools/memi/internal/config"
	"github.com/Dash-AI-Tools/memi/internal/core"
	"github.com/Dash-AI-Tools/memi/internal/server"
)

const sessionCookie = "memi_session"

// App holds the web adapter's dependencies.
type App struct {
	cfg     config.Config
	svc     *core.Service
	log     *slog.Logger
	limiter *core.Limiter
	pages   map[string]*template.Template
	assets  map[string]string // static file -> content version
	mux     *http.ServeMux
}

// Viewer is the signed-in person behind a request.
type Viewer struct {
	User    *core.User
	Actor   core.Actor
	Session string // the session cookie secret
}

// reqState is attached to every request context.
type reqState struct {
	Viewer     *Viewer
	Collection *core.Collection
}

type stateKey struct{}

func state(r *http.Request) *reqState {
	if s, ok := r.Context().Value(stateKey{}).(*reqState); ok {
		return s
	}
	return &reqState{}
}

// viewer returns the signed-in viewer or nil.
func viewer(r *http.Request) *Viewer { return state(r).Viewer }

// New builds the web handler. It serves /, /static/, auth pages, /invite/ and
// everything under /app/.
func New(cfg config.Config, svc *core.Service) http.Handler {
	a := &App{
		cfg: cfg, svc: svc, log: slog.Default(),
		limiter: core.NewLoginLimiter(),
		mux:     http.NewServeMux(),
	}
	a.loadAssets()
	a.loadTemplates()
	a.routes()

	cop := http.NewCrossOriginProtection()
	_ = cop.AddTrustedOrigin(cfg.BaseURL) // ignored if BaseURL carries a path
	var h http.Handler = a.mux
	h = a.withState(h)
	h = cop.Handler(h)
	return a.securityHeaders(h)
}

func (a *App) routes() {
	a.staticRoutes()
	a.landingRoutes()
	a.authRoutes()
	a.inviteRoutes()
	a.feedRoutes()
	a.entryRoutes()
	a.typeRoutes()
	a.dashboardRoutes()
	a.collectionRoutes()
	a.tokenRoutes()
	a.startRoutes()
	a.accountRoutes()
	a.mux.HandleFunc("/", a.page404)
}

// securityHeaders adds the CSP. Inline style attributes are allowed only for
// CSS width bars; scripts and style sheets must be same-origin files.
func (a *App) securityHeaders(next http.Handler) http.Handler {
	const csp = "default-src 'self'; script-src 'self'; style-src 'self'; style-src-attr 'unsafe-inline'; " +
		"img-src 'self' data:; font-src 'self'; connect-src 'self'; form-action 'self'; " +
		"frame-ancestors 'none'; base-uri 'none'; object-src 'none'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", csp)
		next.ServeHTTP(w, r)
	})
}

// withState attaches request state and loads the session (if any).
func (a *App) withState(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		st := &reqState{}
		r = r.WithContext(context.WithValue(r.Context(), stateKey{}, st))
		if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
			actor, u, err := a.svc.AuthenticateSession(r.Context(), c.Value)
			switch {
			case err == nil:
				st.Viewer = &Viewer{User: u, Actor: actor, Session: c.Value}
			case core.IsKind(err, core.Unauthorized):
				a.clearSession(w)
			default:
				a.log.Error("session lookup failed", "err", err)
			}
		}
		next.ServeHTTP(w, r)
	})
}

// page registers a public route.
func (a *App) page(pattern string, h http.HandlerFunc) { a.mux.HandleFunc(pattern, h) }

// user registers a route that needs a signed-in user.
func (a *App) user(pattern string, h http.HandlerFunc) {
	a.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		if viewer(r) == nil {
			a.redirectToLogin(w, r)
			return
		}
		h(w, r)
	})
}

// roleRank orders roles for comparison in the web layer.
func roleRank(r core.Role) int {
	switch r {
	case core.RoleViewer:
		return 1
	case core.RoleEditor:
		return 2
	case core.RoleOwner:
		return 3
	}
	return 0
}

// coll registers a route under a collection ({slug} in the pattern). Non-members
// get 404, members with a lower role get 403. The collection is also made
// available to templates as .Collection.
func (a *App) coll(pattern string, min core.Role, h func(w http.ResponseWriter, r *http.Request, c *core.Collection)) {
	a.user(pattern, func(w http.ResponseWriter, r *http.Request) {
		v := viewer(r)
		c, err := a.svc.GetCollection(r.Context(), v.Actor, r.PathValue("slug"))
		if err != nil {
			a.fail(w, r, err)
			return
		}
		if roleRank(min) > roleRank(core.RoleViewer) {
			if c, err = a.svc.Authorize(r.Context(), v.Actor, c.ID, min); err != nil {
				state(r).Collection = nil
				a.fail(w, r, err)
				return
			}
		}
		state(r).Collection = c
		h(w, r, c)
	})
}

// --- cookies and redirects -------------------------------------------------

func (a *App) setSession(w http.ResponseWriter, secret string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: secret, Path: "/", Expires: expires,
		MaxAge: int(time.Until(expires).Seconds()), HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: a.cfg.SecureCookies(),
	})
}

func (a *App) clearSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: a.cfg.SecureCookies(),
	})
}

func (a *App) redirectToLogin(w http.ResponseWriter, r *http.Request) {
	target := "/login"
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		target += "?next=" + url.QueryEscape(r.URL.RequestURI())
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// safeNext returns next if it is a same-site relative path, else fallback.
func safeNext(next, fallback string) string {
	if next == "" || next[0] != '/' || strings.HasPrefix(next, "//") || strings.HasPrefix(next, "/\\") {
		return fallback
	}
	for _, c := range next {
		if c < 0x20 || c == 0x7f || c == '\\' {
			return fallback
		}
	}
	u, err := url.Parse(next)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil {
		return fallback
	}
	return next
}

func (a *App) clientIP(r *http.Request) string { return server.ClientIP(r, a.cfg.TrustProxy) }

func (a *App) redirect(w http.ResponseWriter, r *http.Request, to string) {
	http.Redirect(w, r, to, http.StatusSeeOther)
}

// collPath builds /app/c/{slug}[/rest].
func collPath(c *core.Collection, rest ...string) string {
	p := "/app/c/" + url.PathEscape(c.Slug)
	for _, s := range rest {
		p += "/" + s
	}
	return p
}
