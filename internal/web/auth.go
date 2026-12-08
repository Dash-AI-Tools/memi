package web

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/Dash-AI-Tools/memi/internal/core"
)

func (a *App) authRoutes() {
	a.page("GET /signup", a.signupPage)
	a.page("POST /signup", a.signupSubmit)
	a.page("GET /login", a.loginPage)
	a.page("POST /login", a.loginSubmit)
	a.page("POST /logout", a.logout)
}

// startSession signs the user in by issuing a session cookie.
func (a *App) startSession(w http.ResponseWriter, r *http.Request, userID string) error {
	secret, expires, err := a.svc.CreateSession(r.Context(), userID)
	if err != nil {
		return err
	}
	a.setSession(w, secret, expires)
	return nil
}

// --- signup ----------------------------------------------------------------

func (a *App) signupPage(w http.ResponseWriter, r *http.Request) {
	next := safeNext(r.URL.Query().Get("next"), "")
	if viewer(r) != nil {
		a.redirect(w, r, safeNext(next, "/app"))
		return
	}
	f := newForm(map[string]string{"invite": r.URL.Query().Get("invite"), "next": next})
	a.renderSignup(w, r, http.StatusOK, f)
}

func (a *App) renderSignup(w http.ResponseWriter, r *http.Request, status int, f *Form) {
	code := f.Val("invite")
	var preview *core.InvitePreview
	if code != "" {
		if p, err := a.svc.InviteInfo(r.Context(), code); err == nil {
			preview = p
		}
	}
	a.render(w, r, status, "signup.html", Data{
		"Title": "Create your account", "Form": f, "Preview": preview,
		"InviteGiven": code != "", "Closed": !a.cfg.AllowSignup && preview == nil,
	})
}

func (a *App) signupSubmit(w http.ResponseWriter, r *http.Request) {
	f := formFrom(r)
	code := strings.TrimSpace(f.Val("invite"))
	u, err := a.svc.Register(r.Context(), core.RegisterInput{
		Name: f.Val("name"), Email: f.Val("email"),
		Password: r.PostFormValue("password"), InviteCode: code,
	})
	if err != nil {
		if f.Apply(err) {
			a.renderSignup(w, r, formStatus(err), f)
			return
		}
		a.fail(w, r, err)
		return
	}
	if err := a.startSession(w, r, u.ID); err != nil {
		a.fail(w, r, err)
		return
	}
	target := safeNext(f.Val("next"), "/app/start")
	if code != "" {
		actor := core.Actor{UserID: u.ID, Scope: core.ScopeWrite}
		if c, err := a.svc.AcceptInvite(r.Context(), actor, code); err == nil {
			a.flash(w, "ok", "Welcome to Memi. You joined "+c.Name+".")
			a.redirect(w, r, collPath(c))
			return
		}
		a.flash(w, "error", "Your account is ready, but the invite could not be used. Ask for a new link.")
	} else {
		a.flash(w, "ok", "Welcome to Memi.")
	}
	a.redirect(w, r, target)
}

// --- login -----------------------------------------------------------------

func (a *App) loginPage(w http.ResponseWriter, r *http.Request) {
	next := safeNext(r.URL.Query().Get("next"), "")
	if viewer(r) != nil {
		a.redirect(w, r, safeNext(next, "/app"))
		return
	}
	a.renderLogin(w, r, http.StatusOK, newForm(map[string]string{"next": next}))
}

func (a *App) renderLogin(w http.ResponseWriter, r *http.Request, status int, f *Form) {
	signup := "/signup"
	if next := f.Val("next"); next != "" {
		signup += "?next=" + url.QueryEscape(next)
		if code, ok := strings.CutPrefix(next, "/invite/"); ok && code != "" {
			signup = "/signup?invite=" + url.QueryEscape(code)
		}
	}
	a.render(w, r, status, "login.html", Data{"Title": "Sign in", "Form": f, "SignupURL": signup})
}

func (a *App) loginSubmit(w http.ResponseWriter, r *http.Request) {
	f := formFrom(r)
	email := strings.ToLower(strings.TrimSpace(f.Val("email")))
	emailKey, ipKey := "email:"+email, "ip:"+a.clientIP(r)
	if a.limiter.Blocked(emailKey) || a.limiter.Blocked(ipKey) {
		f.Message = "Too many attempts. Wait about 15 minutes and try again."
		w.Header().Set("Retry-After", "900")
		a.renderLogin(w, r, http.StatusTooManyRequests, f)
		return
	}
	u, err := a.svc.Login(r.Context(), email, r.PostFormValue("password"))
	if err != nil {
		if core.IsKind(err, core.Unauthorized) {
			a.limiter.Fail(emailKey)
			a.limiter.Fail(ipKey)
			f.Message = "That email and password do not match."
			a.renderLogin(w, r, http.StatusUnauthorized, f)
			return
		}
		a.fail(w, r, err)
		return
	}
	a.limiter.Reset(emailKey)
	if err := a.startSession(w, r, u.ID); err != nil {
		a.fail(w, r, err)
		return
	}
	a.redirect(w, r, safeNext(f.Val("next"), "/app"))
}

// --- logout ----------------------------------------------------------------

func (a *App) logout(w http.ResponseWriter, r *http.Request) {
	if v := viewer(r); v != nil {
		if err := a.svc.DeleteSession(r.Context(), v.Session); err != nil {
			a.log.Error("delete session", "err", err)
		}
	}
	a.clearSession(w)
	a.redirect(w, r, "/")
}
