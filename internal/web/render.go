package web

import (
	"bytes"
	"embed"
	"encoding/base64"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
	"unicode"

	"github.com/Dash-AI-Tools/memi/internal/core"
	"github.com/Dash-AI-Tools/memi/internal/server"
)

//go:embed templates/*.html
var templateFS embed.FS

// Data is the per-page template data. render adds the shared keys (User,
// Collections, Collection, Flash, BaseURL, SignupOpen, Shell, Title, Nav).
type Data map[string]any

// Flash is a one-shot message shown at the top of the next page.
type Flash struct {
	Kind string // "ok" or "error"
	Text string
}

// Option is an entry of a <select>.
type Option struct{ Value, Label string }

func (a *App) funcs() template.FuncMap {
	return template.FuncMap{
		"asset": a.asset,
		"dict": func(kv ...any) map[string]any {
			m := make(map[string]any, len(kv)/2)
			for i := 0; i+1 < len(kv); i += 2 {
				m[fmt.Sprint(kv[i])] = kv[i+1]
			}
			return m
		},
		"upperFirst": upperFirst,
		"lower":      strings.ToLower,
		"fieldMsg": func(label, msg string) string {
			for _, p := range []string{"is ", "must ", "does ", "cannot ", "needs "} {
				if strings.HasPrefix(msg, p) && label != "" {
					return label + " " + msg
				}
			}
			return upperFirst(msg)
		},
		"date":     func(t time.Time) string { return t.UTC().Format("2 Jan 2006") },
		"datetime": func(t time.Time) string { return t.UTC().Format("2 Jan 2006, 15:04 UTC") },
		"ago":      ago,
		"collURL":  func(c *core.Collection, rest ...string) string { return collPath(c, rest...) },
		"isOwner":  func(r core.Role) bool { return r == core.RoleOwner },
		"canEdit":  func(r core.Role) bool { return roleRank(r) >= roleRank(core.RoleEditor) },
		"role":     func(r core.Role) string { return string(r) },
		"hue":      typeHue,
		"viewHue":  viewHue,
	}
}

func upperFirst(s string) string {
	for i, r := range s {
		return string(unicode.ToUpper(r)) + s[i+len(string(r)):]
	}
	return s
}

// ago renders a coarse relative time ("3 hours ago").
func ago(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return plural(int(d.Minutes()), "minute") + " ago"
	case d < 48*time.Hour:
		return plural(int(d.Hours()), "hour") + " ago"
	case d < 60*24*time.Hour:
		return plural(int(d.Hours()/24), "day") + " ago"
	}
	return t.UTC().Format("2 Jan 2006")
}

func plural(n int, unit string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", unit)
	}
	return fmt.Sprintf("%d %ss", n, unit)
}

// loadTemplates parses every templates/<page>.html together with all
// templates/_*.html partials (layout and shared components). Files starting
// with "_" are partials; the rest are pages addressed by file name.
func (a *App) loadTemplates() {
	a.pages = map[string]*template.Template{}
	entries, err := fs.ReadDir(templateFS, "templates")
	if err != nil {
		panic(err)
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, "_") {
			continue
		}
		t, err := template.New(name).Funcs(a.funcs()).ParseFS(templateFS, "templates/_*.html", path.Join("templates", name))
		if err != nil {
			panic(fmt.Sprintf("web: parse template %s: %v", name, err))
		}
		a.pages[name] = t
	}
}

// render executes a page inside the layout. status is the HTTP status.
func (a *App) render(w http.ResponseWriter, r *http.Request, status int, page string, data Data) {
	t, ok := a.pages[page]
	if !ok {
		a.log.Error("unknown template", "page", page)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if data == nil {
		data = Data{}
	}
	st := state(r)
	data["BaseURL"] = a.cfg.BaseURL
	data["SignupOpen"] = a.cfg.AllowSignup
	data["Path"] = r.URL.Path
	if _, ok := data["Form"]; !ok {
		data["Form"] = &Form{}
	}
	if _, ok := data["Collection"]; !ok && st.Collection != nil {
		data["Collection"] = st.Collection
	}
	if st.Viewer != nil {
		data["User"] = st.Viewer.User
		data["Shell"] = strings.HasPrefix(r.URL.Path, "/app")
		if data["Shell"] == true {
			cs, err := a.svc.ListCollections(r.Context(), st.Viewer.Actor)
			if err != nil {
				a.log.Error("list collections", "err", err)
			}
			data["Collections"] = cs
		}
	}
	if f := a.takeFlash(w, r); f != nil {
		data["Flash"] = f
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "layout", data); err != nil {
		a.log.Error("render", "page", page, "err", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "private, no-store")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

// --- flash -----------------------------------------------------------------

const flashCookie = "memi_flash"

// flash queues a message for the next rendered page.
func (a *App) flash(w http.ResponseWriter, kind, text string) {
	v := base64.RawURLEncoding.EncodeToString([]byte(kind + "\n" + text))
	if len(v) > 1500 {
		v = v[:1500]
	}
	http.SetCookie(w, &http.Cookie{
		Name: flashCookie, Value: v, Path: "/", MaxAge: 120, HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: a.cfg.SecureCookies(),
	})
}

func (a *App) takeFlash(w http.ResponseWriter, r *http.Request) *Flash {
	c, err := r.Cookie(flashCookie)
	if err != nil {
		return nil
	}
	http.SetCookie(w, &http.Cookie{Name: flashCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: a.cfg.SecureCookies()})
	b, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil {
		return nil
	}
	kind, text, ok := strings.Cut(string(b), "\n")
	if !ok || text == "" || (kind != "ok" && kind != "error") {
		return nil
	}
	return &Flash{Kind: kind, Text: text}
}

// --- errors ----------------------------------------------------------------

// fail renders an error page for err, mapping core.Error kinds to statuses.
func (a *App) fail(w http.ResponseWriter, r *http.Request, err error) {
	status := core.HTTPStatus(err)
	e, isCore := core.AsError(err)
	if isCore && e.Kind == core.Unauthorized {
		if viewer(r) == nil {
			a.redirectToLogin(w, r)
			return
		}
		status = http.StatusForbidden
	}
	title, msg := "", ""
	switch {
	case !isCore:
		a.log.Error("web handler error", "path", server.LoggablePath(r.URL.Path), "err", err)
		status, title, msg = http.StatusInternalServerError, "Something went wrong", "An unexpected error occurred. Please try again; if it keeps happening check the server logs."
	case status == http.StatusNotFound:
		title, msg = "Not found", "We could not find that page. It may not exist, or you may not have access to it."
	case status == http.StatusForbidden:
		title, msg = "Not allowed", e.Message
	default:
		title, msg = http.StatusText(status), e.Error()
	}
	a.errorPage(w, r, status, title, msg)
}

func (a *App) errorPage(w http.ResponseWriter, r *http.Request, status int, title, msg string) {
	a.render(w, r, status, "error.html", Data{"Title": title, "Status": status, "Message": msg})
}

func (a *App) page404(w http.ResponseWriter, r *http.Request) {
	a.fail(w, r, core.NewError(core.NotFound, "not found"))
}

// --- forms -----------------------------------------------------------------

// Form carries submitted values and validation messages back to a template.
type Form struct {
	Values  map[string]string
	Errors  map[string]string
	Message string // form-level error, shown in an alert above the form
}

// formFrom captures the posted values (passwords are never echoed back).
func formFrom(r *http.Request) *Form {
	f := &Form{Values: map[string]string{}, Errors: map[string]string{}}
	_ = r.ParseForm()
	for k, v := range r.PostForm {
		if len(v) > 0 && !strings.Contains(k, "password") {
			f.Values[k] = v[0]
		}
	}
	return f
}

func newForm(values map[string]string) *Form {
	f := &Form{Values: map[string]string{}, Errors: map[string]string{}}
	for k, v := range values {
		f.Values[k] = v
	}
	return f
}

// Val returns the value of a field ("" if unset). Safe on a nil Form.
func (f *Form) Val(name string) string {
	if f == nil {
		return ""
	}
	return f.Values[name]
}

// Err returns the message for a field. Safe on a nil Form.
func (f *Form) Err(name string) string {
	if f == nil {
		return ""
	}
	return f.Errors[name]
}

// Failed reports whether the form has any error.
func (f *Form) Failed() bool { return f != nil && (f.Message != "" || len(f.Errors) > 0) }

// Apply records err on the form: per-field messages from a core validation
// error, or a form-level message for any other core error. It returns false
// (and leaves the form untouched) for unexpected non-core errors, which the
// caller should hand to a.fail.
func (f *Form) Apply(err error) bool {
	e, ok := core.AsError(err)
	if !ok {
		return false
	}
	if f.Errors == nil {
		f.Errors = map[string]string{}
	}
	if len(e.Fields) > 0 {
		for k, v := range e.Fields {
			f.Errors[k] = v
		}
		if e.Message != "" && e.Message != "invalid input" {
			f.Message = e.Message
		} else {
			f.Message = "Please fix the problems below."
		}
		return true
	}
	f.Message = e.Message
	return true
}

// formStatus is the HTTP status for re-rendering a failed form.
func formStatus(err error) int {
	switch s := core.HTTPStatus(err); s {
	case http.StatusInternalServerError:
		return s
	default:
		if core.IsKind(err, core.Validation) {
			return http.StatusUnprocessableEntity
		}
		return s
	}
}
