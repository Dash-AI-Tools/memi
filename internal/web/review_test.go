package web

import (
	"context"
	"encoding/json"
	"html"
	"net/url"
	"regexp"
	"testing"

	"github.com/Dash-AI-Tools/memi/internal/core"
)

// The curl example shown next to a new token must be a request the API accepts.
func TestTokenCurlSnippetCreatesAnEntry(t *testing.T) {
	e := newEnv(t, true)
	b := e.browser()
	b.signup("Ana", "ana@example.com")
	r := b.post("/app/tokens", url.Values{"name": {"Curl"}, "scope": {"write"}})
	wantStatus(t, r, 200)
	secret := regexp.MustCompile(`memi_[a-z2-7]{52}`).FindString(r.Body)
	m := regexp.MustCompile(`-d '(\{[^']*\})'`).FindStringSubmatch(html.UnescapeString(r.Body))
	if secret == "" || m == nil {
		t.Fatalf("snippet not found: %.1500s", r.Body)
	}
	var in core.CreateEntryInput
	if err := json.Unmarshal([]byte(m[1]), &in); err != nil {
		t.Fatal(err)
	}
	actor, err := e.svc.AuthenticateToken(context.Background(), secret)
	if err != nil {
		t.Fatal(err)
	}
	col, err := e.svc.ResolveCollection(context.Background(), actor, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CreateEntry(context.Background(), actor, col.ID, in); err != nil {
		t.Fatalf("the curl snippet body %s is rejected: %v", m[1], err)
	}
}
