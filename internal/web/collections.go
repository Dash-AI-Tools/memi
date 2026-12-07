package web

import (
	"net/http"
	"strings"
	"time"

	"github.com/Dash-AI-Tools/memi/internal/core"
)

func (a *App) collectionRoutes() {
	a.user("GET /app/collections/new", a.newCollectionPage)
	a.user("POST /app/collections/new", a.newCollectionSubmit)
	a.coll("GET /app/c/{slug}/settings", core.RoleViewer, a.settingsPage)
	a.coll("POST /app/c/{slug}/settings", core.RoleOwner, a.settingsUpdate)
	a.coll("POST /app/c/{slug}/members/{uid}/role", core.RoleOwner, a.memberRole)
	a.coll("POST /app/c/{slug}/members/{uid}/remove", core.RoleOwner, a.memberRemove)
	a.coll("POST /app/c/{slug}/invites", core.RoleOwner, a.inviteCreate)
	a.coll("POST /app/c/{slug}/invites/{id}/revoke", core.RoleOwner, a.inviteRevoke)
	a.coll("POST /app/c/{slug}/delete", core.RoleOwner, a.collectionDelete)
	a.coll("POST /app/c/{slug}/leave", core.RoleViewer, a.collectionLeave)
}

// commonZones is a curated list of IANA zones; the collection's current zone
// is always added when missing.
var commonZones = []string{
	"UTC", "America/Los_Angeles", "America/Denver", "America/Chicago", "America/New_York",
	"America/Toronto", "America/Mexico_City", "America/Bogota", "America/Lima", "America/Santiago",
	"America/Argentina/Buenos_Aires", "America/Sao_Paulo", "Atlantic/Reykjavik", "Europe/London",
	"Europe/Lisbon", "Europe/Madrid", "Europe/Paris", "Europe/Berlin", "Europe/Rome", "Europe/Amsterdam",
	"Europe/Stockholm", "Europe/Athens", "Europe/Istanbul", "Europe/Moscow", "Africa/Cairo",
	"Africa/Lagos", "Africa/Johannesburg", "Asia/Dubai", "Asia/Karachi", "Asia/Kolkata", "Asia/Dhaka",
	"Asia/Bangkok", "Asia/Singapore", "Asia/Shanghai", "Asia/Hong_Kong", "Asia/Tokyo", "Asia/Seoul",
	"Australia/Perth", "Australia/Sydney", "Pacific/Auckland", "Pacific/Honolulu",
}

func tzOptions(current string) []Option {
	opts := make([]Option, 0, len(commonZones)+1)
	seen := false
	for _, z := range commonZones {
		if z == current {
			seen = true
		}
		opts = append(opts, Option{z, z})
	}
	if !seen && current != "" {
		opts = append([]Option{{current, current}}, opts...)
	}
	return opts
}

// --- create ----------------------------------------------------------------

func (a *App) newCollectionPage(w http.ResponseWriter, r *http.Request) {
	cfg := a.svc.Config()
	f := newForm(map[string]string{"timezone": cfg.DefaultTimezone, "currency": cfg.DefaultCurrency})
	a.renderNewCollection(w, r, http.StatusOK, f)
}

func (a *App) renderNewCollection(w http.ResponseWriter, r *http.Request, status int, f *Form) {
	a.render(w, r, status, "collection_new.html", Data{
		"Title": "New collection", "Nav": "new", "Form": f, "Zones": tzOptions(f.Val("timezone")),
	})
}

func (a *App) newCollectionSubmit(w http.ResponseWriter, r *http.Request) {
	f := formFrom(r)
	c, err := a.svc.CreateCollection(r.Context(), viewer(r).Actor, core.CreateCollectionInput{
		Name: f.Val("name"), Description: f.Val("description"),
		Timezone: f.Val("timezone"), Currency: f.Val("currency"),
	})
	if err != nil {
		if f.Apply(err) {
			a.renderNewCollection(w, r, formStatus(err), f)
			return
		}
		a.fail(w, r, err)
		return
	}
	a.flash(w, "ok", "Collection created. Invite the people you share it with from the Invite section below.")
	a.redirect(w, r, collPath(c, "settings"))
}

// --- settings --------------------------------------------------------------

// invitedLink is a freshly created invite link, shown once.
type invitedLink struct {
	URL     string
	Role    core.Role
	Expires time.Time
}

func (a *App) settingsPage(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	a.renderSettings(w, r, c, http.StatusOK, Data{})
}

// renderSettings loads members (and invites for owners) and renders the page.
// d may carry Form (settings form), DeleteForm and NewInvite.
func (a *App) renderSettings(w http.ResponseWriter, r *http.Request, c *core.Collection, status int, d Data) {
	v := viewer(r)
	members, err := a.svc.ListMembers(r.Context(), v.Actor, c.ID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	owner := c.Role == core.RoleOwner
	if owner {
		invites, err := a.svc.ListInvites(r.Context(), v.Actor, c.ID)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		d["Invites"] = invites
	}
	if _, ok := d["Form"]; !ok {
		d["Form"] = newForm(map[string]string{
			"name": c.Name, "description": c.Description, "timezone": c.Timezone, "currency": c.Currency,
		})
	}
	if _, ok := d["DeleteForm"]; !ok {
		d["DeleteForm"] = &Form{}
	}
	d["Title"], d["Nav"] = "Settings", "settings"
	d["Members"], d["IsOwner"] = members, owner
	d["Zones"] = tzOptions(d["Form"].(*Form).Val("timezone"))
	a.render(w, r, status, "settings.html", d)
}

// actionFailed reports a failed settings action as a flash message and sends
// the user back to the settings page.
func (a *App) actionFailed(w http.ResponseWriter, r *http.Request, c *core.Collection, err error) {
	e, ok := core.AsError(err)
	if !ok || e.Kind == core.NotFound || e.Kind == core.Unauthorized {
		a.fail(w, r, err)
		return
	}
	a.flash(w, "error", e.Error())
	a.redirect(w, r, collPath(c, "settings"))
}

func (a *App) settingsUpdate(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	f := formFrom(r)
	name, desc, tz, cur := f.Val("name"), f.Val("description"), f.Val("timezone"), f.Val("currency")
	_, err := a.svc.UpdateCollection(r.Context(), viewer(r).Actor, c.ID, core.UpdateCollectionInput{
		Name: &name, Description: &desc, Timezone: &tz, Currency: &cur,
	})
	if err != nil {
		if f.Apply(err) {
			a.renderSettings(w, r, c, formStatus(err), Data{"Form": f})
			return
		}
		a.fail(w, r, err)
		return
	}
	a.flash(w, "ok", "Settings saved.")
	a.redirect(w, r, collPath(c, "settings"))
}

func (a *App) memberRole(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	role := core.Role(strings.TrimSpace(r.PostFormValue("role")))
	if err := a.svc.SetMemberRole(r.Context(), viewer(r).Actor, c.ID, r.PathValue("uid"), role); err != nil {
		a.actionFailed(w, r, c, err)
		return
	}
	a.flash(w, "ok", "Role updated.")
	a.redirect(w, r, collPath(c, "settings"))
}

func (a *App) memberRemove(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	if err := a.svc.RemoveMember(r.Context(), viewer(r).Actor, c.ID, r.PathValue("uid")); err != nil {
		a.actionFailed(w, r, c, err)
		return
	}
	a.flash(w, "ok", "Member removed.")
	a.redirect(w, r, collPath(c, "settings"))
}

func (a *App) inviteCreate(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	role := core.Role(r.PostFormValue("role"))
	inv, code, err := a.svc.CreateInvite(r.Context(), viewer(r).Actor, c.ID, role)
	if err != nil {
		a.actionFailed(w, r, c, err)
		return
	}
	// Rendered directly (not redirected) so the link is only ever shown once.
	a.renderSettings(w, r, c, http.StatusOK, Data{
		"NewInvite": &invitedLink{URL: a.svc.InviteURL(code), Role: inv.Role, Expires: inv.ExpiresAt},
	})
}

func (a *App) inviteRevoke(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	if err := a.svc.RevokeInvite(r.Context(), viewer(r).Actor, c.ID, r.PathValue("id")); err != nil {
		a.actionFailed(w, r, c, err)
		return
	}
	a.flash(w, "ok", "Invite revoked.")
	a.redirect(w, r, collPath(c, "settings"))
}

func (a *App) collectionDelete(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	f := formFrom(r)
	if err := a.svc.DeleteCollection(r.Context(), viewer(r).Actor, c.ID, f.Val("confirm")); err != nil {
		if core.IsKind(err, core.Validation) && f.Apply(err) {
			a.renderSettings(w, r, c, http.StatusUnprocessableEntity, Data{"DeleteForm": f})
			return
		}
		a.actionFailed(w, r, c, err)
		return
	}
	a.flash(w, "ok", "Collection \""+c.Name+"\" was deleted.")
	a.redirect(w, r, "/app")
}

func (a *App) collectionLeave(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	if err := a.svc.LeaveCollection(r.Context(), viewer(r).Actor, c.ID); err != nil {
		a.actionFailed(w, r, c, err)
		return
	}
	a.flash(w, "ok", "You left \""+c.Name+"\".")
	a.redirect(w, r, "/app")
}
