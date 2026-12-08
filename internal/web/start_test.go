package web

import (
	"context"
	"net/url"
	"regexp"
	"testing"

	"github.com/Dash-AI-Tools/memi/internal/core"
)

func TestGetStartedFlow(t *testing.T) {
	e := newEnv(t, true)
	b := e.browser()
	up := b.signup("Sam", "sam@example.com")
	if loc := up.Header.Get("Location"); loc != "/app/start" {
		t.Fatalf("signup should land on the guide, got %q", loc)
	}
	stage := func() string {
		t.Helper()
		r := b.get("/app/start/status")
		wantStatus(t, r, 200)
		m := regexp.MustCompile(`"stage":"([a-z]+)"`).FindStringSubmatch(r.Body)
		if m == nil {
			t.Fatalf("status body: %s", r.Body)
		}
		return m[1]
	}
	if s := stage(); s != "none" {
		t.Fatalf("stage = %q, want none", s)
	}
	page := b.get("/app/start")
	wantStatus(t, page, 200)
	wantBody(t, page, "Which agent are you connecting?", `value="cursor"`)
	wantNoBody(t, page, "data-poll")

	bad := b.post("/app/start", url.Values{"client": {"fax"}})
	wantStatus(t, bad, 422)

	made := b.post("/app/start", url.Values{"client": {"cursor"}})
	wantStatus(t, made, 200)
	wantBody(t, made, "Connect Cursor", "~/.cursor/mcp.json", testBase+"/mcp", `data-poll="/app/start/status"`)
	secret := regexp.MustCompile(`memi_[a-z2-7]{52}`).FindString(made.Body)
	if secret == "" {
		t.Fatal("new token secret not shown")
	}
	if s := stage(); s != "token" {
		t.Fatalf("stage = %q, want token", s)
	}
	again := b.get("/app/start")
	wantBody(t, again, "memi_YOUR_TOKEN", "Lost the token?")
	wantNoBody(t, again, secret)

	ctx := context.Background()
	agent, err := e.svc.AuthenticateToken(ctx, secret) // marks the token used
	if err != nil {
		t.Fatal(err)
	}
	if s := stage(); s != "connected" {
		t.Fatalf("stage = %q, want connected", s)
	}
	wantBody(t, b.get("/app/start"), "Now say it once", "remember")

	col, err := e.svc.ResolveCollection(ctx, agent, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CreateEntry(ctx, agent, col.ID, core.CreateEntryInput{Type: "note", Title: "We are out of coffee"}); err != nil {
		t.Fatal(err)
	}
	if s := stage(); s != "done" {
		t.Fatalf("stage = %q, want done", s)
	}
	done := b.get("/app/start")
	wantBody(t, done, "Your agent remembers.", "We are out of coffee", "via Cursor")
	wantNoBody(t, done, "data-poll")
}

func TestGetStartedNeedsSignIn(t *testing.T) {
	e := newEnv(t, true)
	r := e.browser().get("/app/start/status")
	if r.StatusCode != 303 && r.StatusCode != 302 {
		t.Fatalf("status = %d, want a redirect to sign in", r.StatusCode)
	}
}
