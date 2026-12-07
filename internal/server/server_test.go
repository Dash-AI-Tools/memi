package server

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Dash-AI-Tools/memi/internal/config"
	"github.com/Dash-AI-Tools/memi/internal/core"
	"github.com/Dash-AI-Tools/memi/internal/testdb"
)

func newSvc(t *testing.T) *core.Service {
	t.Helper()
	pool, _ := testdb.New(t)
	return core.NewService(pool, core.Config{AllowSignup: true, BcryptCost: 4})
}

func get(t *testing.T, h http.Handler, method, path string, hdr ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func tag(name string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, name+":"+r.URL.Path) })
}

func TestMountsAndHeaders(t *testing.T) {
	svc := newSvc(t)
	cfg := config.Config{BaseURL: "https://memi.example.com"}
	h := New(cfg, svc, Handlers{MCP: tag("mcp"), API: tag("api"), Web: tag("web")}).Handler()

	cases := map[string]string{"/mcp": "mcp:/mcp", "/mcp/x": "mcp:/mcp/x", "/api/v1/entries": "api:/api/v1/entries", "/": "web:/", "/app/c/casa": "web:/app/c/casa"}
	for path, want := range cases {
		rec := get(t, h, "GET", path)
		if rec.Body.String() != want {
			t.Errorf("%s -> %q, want %q", path, rec.Body.String(), want)
		}
	}
	rec := get(t, h, "GET", "/")
	for k, v := range map[string]string{"X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY", "Referrer-Policy": "same-origin"} {
		if rec.Header().Get(k) != v {
			t.Errorf("header %s = %q", k, rec.Header().Get(k))
		}
	}
	if rec.Header().Get("Strict-Transport-Security") == "" {
		t.Error("HSTS expected for https base url")
	}

	// nil handlers are not mounted
	bare := New(config.Config{BaseURL: "http://localhost:8080"}, svc, Handlers{}).Handler()
	for _, p := range []string{"/", "/mcp", "/api/v1/x"} {
		if rec := get(t, bare, "GET", p); rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d, want 404", p, rec.Code)
		}
	}
	if rec := get(t, bare, "GET", "/"); rec.Header().Get("Strict-Transport-Security") != "" {
		t.Error("no HSTS over http")
	}
}

func TestHealthz(t *testing.T) {
	svc := newSvc(t)
	h := New(config.Config{}, svc, Handlers{}).Handler()
	if rec := get(t, h, "GET", "/healthz"); rec.Code != 200 || !strings.Contains(rec.Body.String(), "ok") {
		t.Fatalf("healthy: %d %q", rec.Code, rec.Body.String())
	}
	svc.Pool().Close()
	if rec := get(t, h, "GET", "/healthz"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("closed pool: %d, want 503", rec.Code)
	}
}

func TestPanicRecovery(t *testing.T) {
	svc := newSvc(t)
	boom := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("kaboom") })
	h := New(config.Config{}, svc, Handlers{Web: boom}).Handler()
	rec := get(t, h, "GET", "/x")
	if rec.Code != 500 || strings.Contains(rec.Body.String(), "kaboom") {
		t.Fatalf("%d %q", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("security headers must survive panics")
	}
	// server keeps working
	if rec := get(t, h, "GET", "/healthz"); rec.Code != 200 {
		t.Fatal("healthz after panic")
	}
}

func TestBearerHelpers(t *testing.T) {
	svc := newSvc(t)
	ctx := context.Background()
	u, err := svc.Register(ctx, core.RegisterInput{Name: "Ana", Email: "ana@example.com", Password: "a-long-password"})
	if err != nil {
		t.Fatal(err)
	}
	actor := core.Actor{UserID: u.ID, Scope: core.ScopeWrite}
	tok, secret, err := svc.CreateToken(ctx, actor, core.CreateTokenInput{Name: "agent", Scope: core.ScopeRead})
	if err != nil {
		t.Fatal(err)
	}

	for header, want := range map[string]bool{"Bearer " + secret: true, "bearer " + secret: true, "Basic abc": false, "Bearer ": false, "": false, secret: false} {
		r := httptest.NewRequest("GET", "/", nil)
		if header != "" {
			r.Header.Set("Authorization", header)
		}
		if _, ok := BearerToken(r); ok != want {
			t.Errorf("BearerToken(%q) ok=%v", header, ok)
		}
	}

	h := New(config.Config{}, svc, Handlers{API: RequireBearer(svc, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a, ok := ActorFromContext(r.Context())
		if !ok {
			t.Error("no actor in context")
		}
		_, _ = io.WriteString(w, a.UserID+"|"+a.TokenID+"|"+a.TokenName+"|"+string(a.Scope))
	}))}).Handler()

	rec := get(t, h, "GET", "/api/v1/x", "Authorization", "Bearer "+secret)
	if want := u.ID + "|" + tok.ID + "|agent|read"; rec.Code != 200 || rec.Body.String() != want {
		t.Fatalf("%d %q want %q", rec.Code, rec.Body.String(), want)
	}
	for _, hdr := range []string{"", "Bearer nope", "Bearer memi_" + strings.Repeat("a", 52)} {
		var args []string
		if hdr != "" {
			args = []string{"Authorization", hdr}
		}
		rec := get(t, h, "GET", "/api/v1/x", args...)
		if rec.Code != 401 || rec.Header().Get("WWW-Authenticate") == "" {
			t.Errorf("%q: %d", hdr, rec.Code)
		}
	}
	if err := svc.RevokeToken(ctx, actor, tok.ID); err != nil {
		t.Fatal(err)
	}
	if rec := get(t, h, "GET", "/api/v1/x", "Authorization", "Bearer "+secret); rec.Code != 401 {
		t.Fatalf("revoked: %d", rec.Code)
	}
}

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.1:5555"
	// The client spoofs a first hop; the proxy appends the real address last.
	r.Header.Set("X-Forwarded-For", "198.51.100.9, 203.0.113.7")
	if got := ClientIP(r, true); got != "203.0.113.7" {
		t.Errorf("trusted: %q", got)
	}
	if got := ClientIP(r, false); got != "10.0.0.1" {
		t.Errorf("untrusted: %q", got)
	}
}

func TestGracefulShutdown(t *testing.T) {
	svc := newSvc(t)
	started := make(chan struct{})
	slow := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		time.Sleep(300 * time.Millisecond)
		_, _ = io.WriteString(w, "done")
	})
	srv := New(config.Config{}, svc, Handlers{Web: slow})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx, ln) }()

	body := make(chan string, 1)
	go func() {
		resp, err := http.Get("http://" + ln.Addr().String() + "/")
		if err != nil {
			body <- "error: " + err.Error()
			return
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		body <- string(b)
	}()
	<-started
	cancel()
	if got := <-body; got != "done" {
		t.Fatalf("in-flight request was cut: %q", got)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not stop")
	}
}
