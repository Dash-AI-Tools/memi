package web

import (
	"encoding/json"
	"net/http"

	"github.com/Dash-AI-Tools/memi/internal/core"
)

func (a *App) tokenRoutes() {
	a.user("GET /app/tokens", a.tokensPage)
	a.user("POST /app/tokens", a.tokenCreate)
	a.user("POST /app/tokens/{id}/revoke", a.tokenRevoke)
}

// newToken is a freshly created token with its connection snippets. The
// secret exists only in this response.
type newToken struct {
	Name, Secret              string
	ClaudeCode, MCPJSON, Curl string
}

func (a *App) snippets(name, secret string) *newToken {
	base := a.cfg.BaseURL
	cfg := map[string]any{"mcpServers": map[string]any{"memi": map[string]any{
		"type": "http", "url": base + "/mcp",
		"headers": map[string]string{"Authorization": "Bearer " + secret},
	}}}
	js, _ := json.MarshalIndent(cfg, "", "  ")
	return &newToken{
		Name: name, Secret: secret,
		ClaudeCode: `claude mcp add --transport http memi ` + base + `/mcp --header "Authorization: Bearer ` + secret + `"`,
		MCPJSON:    string(js),
		Curl: "curl -X POST " + base + "/api/v1/entries \\\n" +
			"  -H \"Authorization: Bearer " + secret + "\" \\\n" +
			"  -H \"Content-Type: application/json\" \\\n" +
			"  -d '{\"type\": \"note\", \"title\": \"Hello from curl\", \"data\": {\"body\": \"It works.\"}}'",
	}
}

func (a *App) tokensPage(w http.ResponseWriter, r *http.Request) {
	a.renderTokens(w, r, http.StatusOK, newForm(map[string]string{"scope": "write"}), nil)
}

func (a *App) renderTokens(w http.ResponseWriter, r *http.Request, status int, f *Form, nt *newToken) {
	v := viewer(r)
	tokens, err := a.svc.ListTokens(r.Context(), v.Actor)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	colls, err := a.svc.ListCollections(r.Context(), v.Actor)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	names := map[string]string{}
	opts := []Option{{"", "Personal collection (default)"}}
	for _, c := range colls {
		names[c.ID] = c.Name
		if !c.IsPersonal && roleRank(c.Role) >= roleRank(core.RoleEditor) {
			opts = append(opts, Option{c.Slug, c.Name})
		}
	}
	a.render(w, r, status, "tokens.html", Data{
		"Title": "API tokens", "Nav": "tokens", "Form": f, "Tokens": tokens,
		"CollectionNames": names, "CollectionOptions": opts, "New": nt,
	})
}

func (a *App) tokenCreate(w http.ResponseWriter, r *http.Request) {
	f := formFrom(r)
	t, secret, err := a.svc.CreateToken(r.Context(), viewer(r).Actor, core.CreateTokenInput{
		Name: f.Val("name"), Scope: core.Scope(f.Val("scope")), DefaultCollection: f.Val("default_collection"),
	})
	if err != nil {
		if f.Apply(err) {
			a.renderTokens(w, r, formStatus(err), f, nil)
			return
		}
		a.fail(w, r, err)
		return
	}
	// Rendered directly so the secret is never stored in a cookie or URL.
	a.renderTokens(w, r, http.StatusOK, newForm(map[string]string{"scope": "write"}), a.snippets(t.Name, secret))
}

func (a *App) tokenRevoke(w http.ResponseWriter, r *http.Request) {
	if err := a.svc.RevokeToken(r.Context(), viewer(r).Actor, r.PathValue("id")); err != nil {
		a.fail(w, r, err)
		return
	}
	a.flash(w, "ok", "Token revoked. Agents using it can no longer connect.")
	a.redirect(w, r, "/app/tokens")
}
