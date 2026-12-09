package web

import (
	"context"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/Dash-AI-Tools/memi/internal/config"
	"github.com/Dash-AI-Tools/memi/internal/core"
	"github.com/Dash-AI-Tools/memi/internal/testdb"
)

const testBase = "http://memi.test:8080"

type env struct {
	t    *testing.T
	srv  *httptest.Server
	open *core.Service // always allows signup; used to seed data
	svc  *core.Service // what the web app uses
}

func newEnv(t *testing.T, allowSignup bool) *env { return newEnvMax(t, allowSignup, 0) }

// newEnvMax is newEnv with a per-attachment size cap (0 = unlimited).
func newEnvMax(t *testing.T, allowSignup bool, maxUpload int64) *env {
	return newEnvStore(t, allowSignup, maxUpload, nil)
}

// newEnvStore is newEnvMax with image attachments in an object store.
func newEnvStore(t *testing.T, allowSignup bool, maxUpload int64, store core.ObjectStore) *env {
	t.Helper()
	pool, _ := testdb.New(t)
	cc := core.Config{AllowSignup: allowSignup, BcryptCost: 4, BaseURL: testBase, MaxUploadBytes: maxUpload, Objects: store}
	svc := core.NewService(pool, cc)
	cc.AllowSignup = true
	open := core.NewService(pool, cc)
	cfg := config.Config{BaseURL: testBase, AllowSignup: allowSignup, TrustProxy: false}
	srv := httptest.NewServer(New(cfg, svc))
	t.Cleanup(srv.Close)
	return &env{t: t, srv: srv, open: open, svc: svc}
}

// browser is a cookie-keeping client that does not follow redirects.
type browser struct {
	t   *testing.T
	e   *env
	c   *http.Client
	hdr http.Header
}

func (e *env) browser() *browser {
	jar, _ := cookiejar.New(nil)
	return &browser{t: e.t, e: e, hdr: http.Header{}, c: &http.Client{
		Jar:           jar,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

type resp struct {
	*http.Response
	Body string
}

func (b *browser) do(method, path string, form url.Values, hdr ...string) resp {
	b.t.Helper()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequest(method, b.e.srv.URL+path, body)
	if err != nil {
		b.t.Fatal(err)
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	res, err := b.c.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	return resp{res, string(data)}
}

func (b *browser) get(path string) resp { b.t.Helper(); return b.do("GET", path, nil) }
func (b *browser) post(path string, form url.Values) resp {
	b.t.Helper()
	return b.do("POST", path, form)
}

// follow GETs the Location of a redirect response.
func (b *browser) follow(r resp) resp {
	b.t.Helper()
	loc := r.Header.Get("Location")
	if loc == "" {
		b.t.Fatalf("no redirect (status %d): %.200s", r.StatusCode, r.Body)
	}
	return b.get(loc)
}

func (b *browser) signup(name, email string) resp {
	b.t.Helper()
	return b.post("/signup", url.Values{"name": {name}, "email": {email}, "password": {"correct horse battery"}})
}

func wantStatus(t *testing.T, r resp, want int) {
	t.Helper()
	if r.StatusCode != want {
		t.Fatalf("status = %d, want %d; location=%q body=%.300s", r.StatusCode, want, r.Header.Get("Location"), r.Body)
	}
}

func wantBody(t *testing.T, r resp, subs ...string) {
	t.Helper()
	text := html.UnescapeString(r.Body)
	for _, s := range subs {
		if !strings.Contains(text, s) {
			t.Errorf("body missing %q:\n%.1500s", s, text)
		}
	}
}

func wantNoBody(t *testing.T, r resp, subs ...string) {
	t.Helper()
	text := html.UnescapeString(r.Body)
	for _, s := range subs {
		if strings.Contains(text, s) {
			t.Errorf("body unexpectedly contains %q", s)
		}
	}
}

func (e *env) actor(email string) (core.Actor, *core.User) {
	e.t.Helper()
	u, err := e.open.Login(context.Background(), email, "correct horse battery")
	if err != nil {
		e.t.Fatal(err)
	}
	return core.Actor{UserID: u.ID, Scope: core.ScopeWrite}, u
}

func (e *env) register(name, email string) core.Actor {
	e.t.Helper()
	if _, err := e.open.Register(context.Background(), core.RegisterInput{Name: name, Email: email, Password: "correct horse battery"}); err != nil {
		e.t.Fatal(err)
	}
	a, _ := e.actor(email)
	return a
}

func TestSignupLogoutFlow(t *testing.T) {
	e := newEnv(t, true)
	b := e.browser()

	if r := b.get("/signup"); r.StatusCode != 200 {
		t.Fatalf("signup page: %d", r.StatusCode)
	}
	r := b.signup("Ana", "ana@example.com")
	wantStatus(t, r, 303)
	if r.Header.Get("Location") != "/app/start" { // new accounts land on the guide
		t.Errorf("redirect = %q", r.Header.Get("Location"))
	}
	var cookie *http.Cookie
	for _, c := range r.Cookies() {
		if c.Name == sessionCookie {
			cookie = c
		}
	}
	if cookie == nil || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Secure {
		t.Fatalf("session cookie wrong: %+v", cookie)
	}

	wantBody(t, b.follow(r), "Connect your first agent")
	home := b.get("/app") // /app -> personal collection
	wantStatus(t, home, 303)
	page := b.follow(home)
	wantStatus(t, page, 200)
	wantBody(t, page, "Ana's memory", "Entries", "Nothing remembered yet", "Dashboards", "Types", "Settings", "API tokens")
	if csp := page.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") {
		t.Errorf("csp = %q", csp)
	}

	out := b.post("/logout", url.Values{})
	wantStatus(t, out, 303)

	// Replaying the old cookie must no longer authenticate.
	b2 := e.browser()
	u, _ := url.Parse(e.srv.URL)
	b2.c.Jar.SetCookies(u, []*http.Cookie{{Name: sessionCookie, Value: cookie.Value, Path: "/"}})
	r2 := b2.get("/app")
	wantStatus(t, r2, 303)
	if !strings.HasPrefix(r2.Header.Get("Location"), "/login?next=") {
		t.Errorf("expected login redirect, got %q", r2.Header.Get("Location"))
	}

	// Duplicate email re-renders with a field error and preserved values.
	dup := e.browser().signup("Ana Two", "ANA@example.com")
	wantStatus(t, dup, 422)
	wantBody(t, dup, "already registered", `value="Ana Two"`, `aria-describedby="e-email"`, `aria-invalid="true"`)
	// Short password.
	short := e.browser().post("/signup", url.Values{"name": {"Z"}, "email": {"z@example.com"}, "password": {"short"}})
	wantStatus(t, short, 422)
	wantBody(t, short, "at least 10 characters", `value="z@example.com"`)
	wantNoBody(t, short, `value="short"`)
}

func TestLoginNextAndGenericError(t *testing.T) {
	e := newEnv(t, true)
	e.register("Ana", "ana@example.com")
	b := e.browser()

	bad := b.post("/login", url.Values{"email": {"ana@example.com"}, "password": {"nope-nope-nope"}})
	unk := b.post("/login", url.Values{"email": {"ghost@example.com"}, "password": {"nope-nope-nope"}})
	wantStatus(t, bad, 401)
	wantStatus(t, unk, 401)
	wantBody(t, bad, "do not match")
	wantBody(t, unk, "do not match")

	r := b.post("/login", url.Values{"email": {"ana@example.com"}, "password": {"correct horse battery"}, "next": {"/app/tokens"}})
	wantStatus(t, r, 303)
	if r.Header.Get("Location") != "/app/tokens" {
		t.Errorf("redirect = %q", r.Header.Get("Location"))
	}
	r = e.browser().post("/login", url.Values{"email": {"ana@example.com"}, "password": {"correct horse battery"}, "next": {"//evil.example/x"}})
	if r.Header.Get("Location") != "/app" {
		t.Errorf("open redirect not blocked: %q", r.Header.Get("Location"))
	}
	// Signed-out access to an app page carries next.
	r = e.browser().get("/app/tokens")
	if r.Header.Get("Location") != "/login?next=%2Fapp%2Ftokens" {
		t.Errorf("login redirect = %q", r.Header.Get("Location"))
	}
}

func TestSafeNext(t *testing.T) {
	cases := map[string]string{
		"/app/x?y=1": "/app/x?y=1", "": "F", "//evil.com": "F", "/\\evil.com": "F", "https://evil.com": "F",
		"javascript:alert(1)": "F", "/ok\r\nSet-Cookie: a=b": "F", "relative": "F", "/a\\b": "F",
	}
	for in, want := range cases {
		if got := safeNext(in, "F"); got != want {
			t.Errorf("safeNext(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLoginThrottling(t *testing.T) {
	e := newEnv(t, true)
	e.register("Ana", "ana@example.com")
	b := e.browser()
	for i := 0; i < 10; i++ {
		r := b.post("/login", url.Values{"email": {"ana@example.com"}, "password": {"wrong-password-1"}})
		wantStatus(t, r, 401)
	}
	r := b.post("/login", url.Values{"email": {"ana@example.com"}, "password": {"correct horse battery"}})
	wantStatus(t, r, 429)
	wantBody(t, r, "Too many attempts")
	if r.Header.Get("Retry-After") == "" {
		t.Error("missing Retry-After")
	}
}

func TestCrossOriginPostRejected(t *testing.T) {
	e := newEnv(t, true)
	e.register("Ana", "ana@example.com")
	form := url.Values{"email": {"ana@example.com"}, "password": {"correct horse battery"}}
	b := e.browser()
	wantStatus(t, b.do("POST", "/login", form, "Sec-Fetch-Site", "cross-site"), 403)
	wantStatus(t, b.do("POST", "/login", form, "Origin", "http://evil.example"), 403)
	wantStatus(t, b.do("POST", "/login", form, "Sec-Fetch-Site", "same-origin"), 303)
	wantStatus(t, b.do("POST", "/logout", url.Values{}, "Origin", testBase), 303)
}

func TestClosedSignupAndInvite(t *testing.T) {
	e := newEnv(t, false)
	owner := e.register("Owner", "owner@example.com")
	ctx := context.Background()
	c, err := e.open.CreateCollection(ctx, owner, core.CreateCollectionInput{Name: "Casa"})
	if err != nil {
		t.Fatal(err)
	}
	_, code, err := e.open.CreateInvite(ctx, owner, c.ID, core.RoleEditor)
	if err != nil {
		t.Fatal(err)
	}

	b := e.browser()
	page := b.get("/signup")
	wantStatus(t, page, 200)
	wantBody(t, page, "invite is required")
	wantNoBody(t, page, `name="password"`)

	refused := b.signup("Luis", "luis@example.com")
	wantStatus(t, refused, 403)
	wantBody(t, refused, "invite is required")

	bad := b.get("/signup?invite=not-a-real-code")
	wantBody(t, bad, "no longer valid")

	ok := b.get("/signup?invite=" + url.QueryEscape(code))
	wantStatus(t, ok, 200)
	wantBody(t, ok, "Casa", `name="password"`)

	r := b.post("/signup", url.Values{"name": {"Luis"}, "email": {"luis@example.com"}, "password": {"correct horse battery"}, "invite": {code}})
	wantStatus(t, r, 303)
	if r.Header.Get("Location") != "/app/c/casa" {
		t.Errorf("redirect = %q", r.Header.Get("Location"))
	}
	wantStatus(t, b.follow(r), 200)
	members, err := e.open.ListMembers(ctx, owner, c.ID)
	if err != nil || len(members) != 2 {
		t.Fatalf("members = %v, err %v", members, err)
	}
	// The invite is single-use.
	wantStatus(t, e.browser().get("/invite/"+code), 404)
}

func TestInviteJoinFlow(t *testing.T) {
	e := newEnv(t, true)
	owner := e.browser()
	wantStatus(t, owner.signup("Ana", "ana@example.com"), 303)

	r := owner.post("/app/collections/new", url.Values{"name": {"Casa"}, "description": {"home"}, "timezone": {"Europe/Madrid"}, "currency": {"eur"}})
	wantStatus(t, r, 303)
	if r.Header.Get("Location") != "/app/c/casa/settings" {
		t.Fatalf("redirect = %q", r.Header.Get("Location"))
	}
	settings := owner.follow(r)
	wantBody(t, settings, "Collection created", "Invite people", "Europe/Madrid", `value="EUR"`)

	inv := owner.post("/app/c/casa/invites", url.Values{"role": {"editor"}})
	wantStatus(t, inv, 200)
	link := regexp.MustCompile(`http://memi\.test:8080/invite/[A-Za-z0-9_-]+`).FindString(html.UnescapeString(inv.Body))
	if link == "" {
		t.Fatalf("invite link not shown: %.2000s", inv.Body)
	}
	// Shown once: not on a fresh load, but the invite is listed.
	again := owner.get("/app/c/casa/settings")
	wantNoBody(t, again, link)
	wantBody(t, again, "Pending invites", "Revoke")

	path := strings.TrimPrefix(link, testBase)
	guest := e.browser()
	page := guest.get(path)
	wantStatus(t, page, 200)
	wantBody(t, page, "Casa", "invited by Ana", "editor", "/login?next=", "/signup?invite=")
	wantNoBody(t, page, "Accept invite")

	wantStatus(t, guest.signup("Luis", "luis@example.com"), 303) // plain signup; no invite
	page = guest.get(path)
	wantBody(t, page, "Accept invite")
	acc := guest.post(path+"/accept", url.Values{})
	wantStatus(t, acc, 303)
	if acc.Header.Get("Location") != "/app/c/casa" {
		t.Errorf("accept redirect = %q", acc.Header.Get("Location"))
	}
	wantBody(t, guest.follow(acc), "You joined Casa", "Luis")

	// Invite used: signed-in visitors see it is gone.
	wantStatus(t, guest.get(path), 404)

	// Editor sees read-only settings with a leave button.
	st := guest.get("/app/c/casa/settings")
	wantStatus(t, st, 200)
	wantBody(t, st, "Only owners can change settings", "Leave collection")
	wantNoBody(t, st, "Delete collection", "Create invite link")
	// And cannot modify.
	wantStatus(t, guest.post("/app/c/casa/settings", url.Values{"name": {"Hacked"}}), 403)
	// A stranger gets 404 for the collection.
	stranger := e.browser()
	stranger.signup("Eve", "eve@example.com")
	wantStatus(t, stranger.get("/app/c/casa"), 404)
}

func TestSettingsOwnerActions(t *testing.T) {
	e := newEnv(t, true)
	ctx := context.Background()
	b := e.browser()
	b.signup("Ana", "ana@example.com")
	anaActor, _ := e.actor("ana@example.com")
	b.post("/app/collections/new", url.Values{"name": {"Casa"}})
	c, _ := e.open.GetCollection(ctx, anaActor, "casa")
	luis := e.register("Luis", "luis@example.com")
	_, code, _ := e.open.CreateInvite(ctx, anaActor, c.ID, core.RoleViewer)
	if _, err := e.open.AcceptInvite(ctx, luis, code); err != nil {
		t.Fatal(err)
	}

	// Validation error keeps values and shows the message by the field.
	bad := b.post("/app/c/casa/settings", url.Values{"name": {"Casa 2"}, "timezone": {"Mars/Base"}, "currency": {"EUR"}})
	wantStatus(t, bad, 422)
	wantBody(t, bad, "Mars/Base", `value="Casa 2"`, `id="e-timezone"`)

	good := b.post("/app/c/casa/settings", url.Values{"name": {"Casa 2"}, "description": {"d"}, "timezone": {"Europe/Madrid"}, "currency": {"EUR"}})
	wantStatus(t, good, 303)
	wantBody(t, b.follow(good), "Settings saved", "Casa 2")

	// Role change and removal.
	r := b.post("/app/c/casa/members/"+luis.UserID+"/role", url.Values{"role": {"editor"}})
	wantStatus(t, r, 303)
	members, _ := e.open.ListMembers(ctx, anaActor, c.ID)
	for _, m := range members {
		if m.UserID == luis.UserID && m.Role != core.RoleEditor {
			t.Errorf("role = %s", m.Role)
		}
	}
	wantStatus(t, b.post("/app/c/casa/members/"+luis.UserID+"/remove", url.Values{}), 303)
	if m, _ := e.open.ListMembers(ctx, anaActor, c.ID); len(m) != 1 {
		t.Errorf("members after remove = %d", len(m))
	}

	// Delete needs the exact name.
	wrong := b.post("/app/c/casa/delete", url.Values{"confirm": {"nope"}})
	wantStatus(t, wrong, 422)
	wantBody(t, wrong, "Type the collection name to confirm does not match")
	del := b.post("/app/c/casa/delete", url.Values{"confirm": {"Casa 2"}})
	wantStatus(t, del, 303)
	wantStatus(t, b.get("/app/c/casa"), 404)
}

func TestLastOwnerProtectionMessage(t *testing.T) {
	e := newEnv(t, true)
	b := e.browser()
	b.signup("Ana", "ana@example.com")
	b.post("/app/collections/new", url.Values{"name": {"Casa"}})
	me, u := e.actor("ana@example.com")
	_ = me

	leave := b.post("/app/c/casa/leave", url.Values{})
	wantStatus(t, leave, 303)
	page := b.follow(leave)
	wantStatus(t, page, 200)
	wantBody(t, page, "needs at least one owner")

	demote := b.post("/app/c/casa/members/"+u.ID+"/role", url.Values{"role": {"viewer"}})
	wantStatus(t, demote, 303)
	wantBody(t, b.follow(demote), "needs at least one owner")
}

func TestTokenCreationShowsSnippets(t *testing.T) {
	e := newEnv(t, true)
	b := e.browser()
	b.signup("Ana", "ana@example.com")

	page := b.get("/app/tokens")
	wantStatus(t, page, 200)
	wantBody(t, page, "No tokens yet")

	r := b.post("/app/tokens", url.Values{"name": {"Claude Code"}, "scope": {"write"}})
	wantStatus(t, r, 200)
	secret := regexp.MustCompile(`memi_[a-z2-7]{52}`).FindString(r.Body)
	if secret == "" {
		t.Fatalf("secret not shown: %.1500s", r.Body)
	}
	wantBody(t, r,
		`claude mcp add --transport http memi http://memi.test:8080/mcp --header "Authorization: Bearer `+secret+`"`,
		`"mcpServers"`, `"url": "http://memi.test:8080/mcp"`, `"Authorization": "Bearer `+secret+`"`,
		"curl -X POST http://memi.test:8080/api/v1/entries", "shown only once", "Claude Code")

	// The secret is gone on reload; the prefix is listed.
	list := b.get("/app/tokens")
	wantNoBody(t, list, secret)
	wantBody(t, list, secret[:12], "never used", "Revoke")

	// Validation error.
	bad := b.post("/app/tokens", url.Values{"name": {" "}, "scope": {"write"}})
	wantStatus(t, bad, 422)
	wantBody(t, bad, "Name is required")

	// Token works against core, then revocation stops it.
	a, err := e.open.AuthenticateToken(context.Background(), secret)
	if err != nil || a.TokenName != "Claude Code" {
		t.Fatalf("token auth: %v %+v", err, a)
	}
	toks, _ := e.open.ListTokens(context.Background(), core.Actor{UserID: a.UserID, Scope: core.ScopeWrite})
	rv := b.post("/app/tokens/"+toks[0].ID+"/revoke", url.Values{})
	wantStatus(t, rv, 303)
	wantBody(t, b.follow(rv), "Token revoked")
	if _, err := e.open.AuthenticateToken(context.Background(), secret); err == nil {
		t.Error("revoked token still authenticates")
	}
}

func TestAccountPageKeepsSession(t *testing.T) {
	e := newEnv(t, true)
	b := e.browser()
	b.signup("Ana", "ana@example.com")
	other := e.browser()
	other.post("/login", url.Values{"email": {"ana@example.com"}, "password": {"correct horse battery"}})
	wantStatus(t, other.get("/app/account"), 200)

	r := b.post("/app/account/name", url.Values{"name": {"Ana Maria"}})
	wantStatus(t, r, 303)
	wantBody(t, b.follow(r), "Name updated", `value="Ana Maria"`)

	bad := b.post("/app/account/password", url.Values{"current_password": {"wrong"}, "new_password": {"a brand new passphrase"}})
	wantStatus(t, bad, 422)
	wantBody(t, bad, "Current password is incorrect")
	weak := b.post("/app/account/password", url.Values{"current_password": {"correct horse battery"}, "new_password": {"short"}})
	wantStatus(t, weak, 422)
	wantBody(t, weak, "at least 10 characters", `id="e-new_password"`)

	ok := b.post("/app/account/password", url.Values{"current_password": {"correct horse battery"}, "new_password": {"a brand new passphrase"}})
	wantStatus(t, ok, 303)
	wantStatus(t, b.get("/app/account"), 200)     // this session survives
	wantStatus(t, other.get("/app/account"), 303) // the other one does not
	if r := e.browser().post("/login", url.Values{"email": {"ana@example.com"}, "password": {"a brand new passphrase"}}); r.StatusCode != 303 {
		t.Errorf("login with new password: %d", r.StatusCode)
	}
}

func TestLanding(t *testing.T) {
	e := newEnv(t, true)
	out := e.browser().get("/")
	wantStatus(t, out, 200)
	wantBody(t, out, "One memory for every agent", "Sign in", "Create your memory",
		`claude mcp add --transport http memi http://memi.test:8080/mcp --header "Authorization: Bearer memi_..."`,
		"docker compose up -d --build", "Dokploy", "https://github.com/Dash-AI-Tools/memi", "MIT")
	wantNoBody(t, out, "Open app")

	b := e.browser()
	b.signup("Ana", "ana@example.com")
	in := b.get("/")
	wantStatus(t, in, 200)
	wantBody(t, in, "Open app")
	wantNoBody(t, in, ">Sign in<")

	closed := newEnv(t, false).browser().get("/")
	wantBody(t, closed, "Sign in")
	wantNoBody(t, closed, "Create your memory", `href="/signup"`)
}

func TestStaticErrorsAndMethods(t *testing.T) {
	e := newEnv(t, true)
	b := e.browser()
	css := b.get("/static/app.css")
	wantStatus(t, css, 200)
	if !strings.Contains(css.Header.Get("Content-Type"), "text/css") || !strings.Contains(css.Header.Get("Cache-Control"), "max-age") {
		t.Errorf("css headers: %v", css.Header)
	}
	v := b.get("/static/app.js?v=abc")
	wantStatus(t, v, 200)
	if !strings.Contains(v.Header.Get("Cache-Control"), "immutable") {
		t.Errorf("versioned asset not immutable: %v", v.Header.Get("Cache-Control"))
	}
	wantStatus(t, b.get("/static/logo.svg"), 200)
	nf := b.get("/does/not/exist")
	wantStatus(t, nf, 404)
	wantBody(t, nf, "Not found")
	if p := b.get("/app/c/zzz"); p.StatusCode != 303 {
		t.Errorf("signed-out collection = %d", p.StatusCode)
	}
	b.signup("Ana", "ana@example.com")
	wantStatus(t, b.get("/app/c/zzz"), 404)
	wantStatus(t, b.get("/app/c/zzz/settings"), 404)
	// The landing page links the assets with versions.
	wantBody(t, b.get("/"), "/static/app.css?v=")
}
