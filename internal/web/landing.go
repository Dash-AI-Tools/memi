package web

import "net/http"

func (a *App) landingRoutes() {
	a.page("GET /{$}", a.landing)
}

func (a *App) landing(w http.ResponseWriter, r *http.Request) {
	a.render(w, r, http.StatusOK, "landing.html", Data{
		"Title": "Memi, a shared memory for your AI agents", "Landing": true,
		"ClaudeCmd": `claude mcp add --transport http memi ` + a.cfg.BaseURL + `/mcp --header "Authorization: Bearer memi_..."`,
	})
}
