package web

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/Dash-AI-Tools/memi/internal/core"
)

// The guided first-run flow: create a token for an agent, connect it, and
// watch it save a first memory. Progress comes from real data (core.AgentProgress),
// so the page is correct however the user got there.
func (a *App) startRoutes() {
	a.user("GET /app/start", a.startPage)
	a.user("POST /app/start", a.startCreate)
	a.user("GET /app/start/status", a.startStatus)
}

// agentClient is one kind of agent the guide has instructions for.
type agentClient struct{ Key, Label string }

var agentClients = []agentClient{
	{"claude-code", "Claude Code"},
	{"cursor", "Cursor"},
	{"other", "Another MCP client"},
	{"api", "A script or shortcut"},
}

func clientLabel(key string) string {
	for _, c := range agentClients {
		if c.Key == key {
			return c.Label
		}
	}
	return ""
}

// startStage names the step the user is on.
func startStage(p *core.AgentProgress) string {
	switch {
	case p.FirstMemory != nil:
		return "done"
	case p.Connected:
		return "connected"
	case p.HasToken:
		return "token"
	}
	return "none"
}

func (a *App) startPage(w http.ResponseWriter, r *http.Request) {
	a.renderStart(w, r, http.StatusOK, newForm(map[string]string{"client": "claude-code"}), nil)
}

func (a *App) renderStart(w http.ResponseWriter, r *http.Request, status int, f *Form, nt *newToken) {
	v := viewer(r)
	p, err := a.svc.AgentProgress(r.Context(), v.Actor)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	colls, err := a.svc.ListCollections(r.Context(), v.Actor)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	_, opts := tokenCollectionOptions(colls)
	client := f.Val("client")
	if clientLabel(client) == "" {
		client = "claude-code"
	}
	var memHref string
	if m := p.FirstMemory; m != nil {
		memHref = "/app/c/" + m.CollectionSlug + "/entries/" + m.EntryID
	}
	a.render(w, r, status, "start.html", Data{
		"Title": "Connect your first agent", "Nav": "start", "Form": f,
		"Progress": p, "Stage": startStage(p), "New": nt,
		"Clients": agentClients, "Client": client, "ClientLabel": clientLabel(client),
		"CollectionOptions": opts, "HasShared": len(opts) > 1, "MemoryHref": memHref,
		"Placeholder": a.snippets("", "memi_YOUR_TOKEN"),
	})
}

func (a *App) startCreate(w http.ResponseWriter, r *http.Request) {
	f := formFrom(r)
	label := clientLabel(f.Val("client"))
	if label == "" {
		f.Errors["client"] = "choose the agent you are connecting"
		a.renderStart(w, r, http.StatusUnprocessableEntity, f, nil)
		return
	}
	name := strings.TrimSpace(f.Val("name"))
	if name == "" {
		name = label
	}
	t, secret, err := a.svc.CreateToken(r.Context(), viewer(r).Actor, core.CreateTokenInput{
		Name: name, Scope: core.ScopeWrite, DefaultCollection: f.Val("default_collection"),
	})
	if err != nil {
		if f.Apply(err) {
			a.renderStart(w, r, formStatus(err), f, nil)
			return
		}
		a.fail(w, r, err)
		return
	}
	// Rendered directly so the secret is never stored in a cookie or URL.
	a.renderStart(w, r, http.StatusOK, f, a.snippets(t.Name, secret))
}

// startStatus lets the open guide notice when the agent connects or saves.
func (a *App) startStatus(w http.ResponseWriter, r *http.Request) {
	p, err := a.svc.AgentProgress(r.Context(), viewer(r).Actor)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]string{"stage": startStage(p)})
}

// tokenCollectionOptions lists where a new token may save by default: the
// personal collection plus shared collections the user can edit.
func tokenCollectionOptions(colls []core.Collection) (names map[string]string, opts []Option) {
	names = map[string]string{}
	opts = []Option{{"", "Personal collection (default)"}}
	for _, c := range colls {
		names[c.ID] = c.Name
		if !c.IsPersonal && roleRank(c.Role) >= roleRank(core.RoleEditor) {
			opts = append(opts, Option{c.Slug, c.Name})
		}
	}
	return names, opts
}
