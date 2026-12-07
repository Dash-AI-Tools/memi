package server

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Dash-AI-Tools/memi/internal/config"
)

func TestClientIPIgnoresMalformedForwardedFor(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.1:5555"
	r.Header.Set("X-Forwarded-For", "203.0.113.7, "+strings.Repeat("A", 4000))
	if got := ClientIP(r, true); got != "10.0.0.1" {
		t.Fatalf("garbage X-Forwarded-For must fall back to the peer address, got %.40q", got)
	}
}

func TestRequestLogDoesNotRecordInviteCodes(t *testing.T) {
	var buf bytes.Buffer
	svc := newSvc(t)
	srv := New(config.Config{}, svc, Handlers{Web: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})})
	srv.log = slog.New(slog.NewTextHandler(&buf, nil))
	get(t, srv.Handler(), "GET", "/invite/SECRETCODE123")
	get(t, srv.Handler(), "POST", "/invite/SECRETCODE123/accept")
	if strings.Contains(buf.String(), "SECRETCODE123") {
		t.Fatalf("invite code leaked into the request log:\n%s", buf.String())
	}
	if !strings.Contains(buf.String(), "/invite/{code}") {
		t.Fatalf("expected redacted path in log:\n%s", buf.String())
	}
}
