package web

import (
	"net/http"

	"github.com/Dash-AI-Tools/memi/internal/core"
)

func (a *App) feedRoutes() {
	a.user("GET /app", a.appHome)
	a.coll("GET /app/c/{slug}", core.RoleViewer, a.collectionHome)
}

// appHome sends the user to their personal collection.
func (a *App) appHome(w http.ResponseWriter, r *http.Request) {
	c, err := a.svc.ResolveCollection(r.Context(), viewer(r).Actor, "")
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.redirect(w, r, collPath(c))
}

// collectionHome is a placeholder for the entries feed.
func (a *App) collectionHome(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	members, err := a.svc.ListMembers(r.Context(), viewer(r).Actor, c.ID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "feed.html", Data{
		"Title": c.Name, "Nav": "feed", "Members": members,
	})
}
