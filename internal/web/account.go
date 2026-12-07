package web

import "net/http"

func (a *App) accountRoutes() {
	a.user("GET /app/account", a.accountPage)
	a.user("POST /app/account/name", a.accountName)
	a.user("POST /app/account/password", a.accountPassword)
}

func (a *App) renderAccount(w http.ResponseWriter, r *http.Request, status int, nameForm, pwForm *Form) {
	u := viewer(r).User
	if nameForm == nil {
		nameForm = newForm(map[string]string{"name": u.Name})
	}
	if pwForm == nil {
		pwForm = &Form{}
	}
	a.render(w, r, status, "account.html", Data{
		"Title": "Account", "Nav": "account", "Form": nameForm, "PasswordForm": pwForm,
	})
}

func (a *App) accountPage(w http.ResponseWriter, r *http.Request) {
	a.renderAccount(w, r, http.StatusOK, nil, nil)
}

func (a *App) accountName(w http.ResponseWriter, r *http.Request) {
	f := formFrom(r)
	if _, err := a.svc.ChangeName(r.Context(), viewer(r).Actor, f.Val("name")); err != nil {
		if f.Apply(err) {
			a.renderAccount(w, r, formStatus(err), f, nil)
			return
		}
		a.fail(w, r, err)
		return
	}
	a.flash(w, "ok", "Name updated.")
	a.redirect(w, r, "/app/account")
}

func (a *App) accountPassword(w http.ResponseWriter, r *http.Request) {
	f := formFrom(r)
	v := viewer(r)
	err := a.svc.ChangePassword(r.Context(), v.Actor, r.PostFormValue("current_password"), r.PostFormValue("new_password"), v.Session)
	if err != nil {
		// core reports problems with the new password under "password".
		if f.Apply(err) {
			if m, ok := f.Errors["password"]; ok {
				f.Errors["new_password"] = m
				delete(f.Errors, "password")
			}
			a.renderAccount(w, r, formStatus(err), nil, f)
			return
		}
		a.fail(w, r, err)
		return
	}
	a.flash(w, "ok", "Password changed. Other devices were signed out.")
	a.redirect(w, r, "/app/account")
}
