package web

import (
	"net/http"
	"net/url"

	"github.com/Dash-AI-Tools/memi/internal/core"
)

func (a *App) inviteRoutes() {
	a.page("GET /invite/{code}", a.invitePage)
	a.user("POST /invite/{code}/accept", a.inviteAccept)
}

func (a *App) invitePage(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	p, err := a.svc.InviteInfo(r.Context(), code)
	if err != nil {
		if e, ok := core.AsError(err); ok && e.Kind == core.NotFound {
			a.render(w, r, http.StatusNotFound, "invite.html", Data{"Title": "Invite", "Invalid": true, "Message": e.Message})
			return
		}
		a.fail(w, r, err)
		return
	}
	next := url.QueryEscape("/invite/" + code)
	a.render(w, r, http.StatusOK, "invite.html", Data{
		"Title": "You are invited", "Preview": p, "Code": code,
		"LoginURL":  "/login?next=" + next,
		"SignupURL": "/signup?invite=" + url.QueryEscape(code),
	})
}

func (a *App) inviteAccept(w http.ResponseWriter, r *http.Request) {
	c, err := a.svc.AcceptInvite(r.Context(), viewer(r).Actor, r.PathValue("code"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.flash(w, "ok", "You joined "+c.Name+".")
	a.redirect(w, r, collPath(c))
}
