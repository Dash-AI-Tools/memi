package web

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/Dash-AI-Tools/memi/internal/core"
	"github.com/Dash-AI-Tools/memi/internal/server"
)

func (a *App) attachmentRoutes() {
	a.coll("POST /app/c/{slug}/entries/{id}/attachments", core.RoleEditor, a.attachmentUpload)
	a.user("POST /app/attachments/{id}/delete", a.attachmentDelete)
	a.page("GET /files/{id}", a.fileDownload)
}

// attachmentUpload stores an uploaded file on an entry. Oversized bodies are
// cut off by MaxBytesReader and reported as a friendly message.
func (a *App) attachmentUpload(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	e, err := a.entryInCollection(r, c)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	back := collPath(c, "entries", e.ID)
	max := a.svc.Config().MaxUploadBytes
	tooBig := func() {
		a.flash(w, "error", "That file is too large. The maximum attachment size is "+humanSize(max)+".")
		a.redirect(w, r, back)
	}
	if max > 0 {
		// Allow a little room for the multipart envelope around the file.
		r.Body = http.MaxBytesReader(w, r.Body, max+(1<<20))
	}
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			tooBig()
			return
		}
		a.flash(w, "error", "The upload could not be read. Choose a file and try again.")
		a.redirect(w, r, back)
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		a.flash(w, "error", "Choose a file to upload.")
		a.redirect(w, r, back)
		return
	}
	defer file.Close()
	reader := io.Reader(file)
	if max > 0 {
		reader = io.LimitReader(file, max+1)
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if _, err := a.svc.AddAttachment(r.Context(), viewer(r).Actor, e.ID, hdr.Filename, hdr.Header.Get("Content-Type"), data); err != nil {
		if core.IsKind(err, core.TooLarge) {
			tooBig()
			return
		}
		if ce, ok := core.AsError(err); ok && ce.Kind != core.NotFound && ce.Kind != core.Unauthorized {
			a.flash(w, "error", ce.Error())
			a.redirect(w, r, back)
			return
		}
		a.fail(w, r, err)
		return
	}
	a.flash(w, "ok", "File attached.")
	a.redirect(w, r, back)
}

func (a *App) attachmentDelete(w http.ResponseWriter, r *http.Request) {
	if err := a.svc.DeleteAttachment(r.Context(), viewer(r).Actor, r.PathValue("id")); err != nil {
		a.fail(w, r, err)
		return
	}
	a.flash(w, "ok", "Attachment removed.")
	a.redirect(w, r, safeNext(r.PostFormValue("next"), "/app"))
}

// fileDownload serves an attachment to a signed-in member (session cookie) or
// to a bearer token. Active content is never rendered inline.
func (a *App) fileDownload(w http.ResponseWriter, r *http.Request) {
	var actor core.Actor
	switch {
	case r.Header.Get("Authorization") != "":
		act, err := server.AuthenticateBearer(r.Context(), a.svc, r)
		if err != nil {
			w.Header().Set("WWW-Authenticate", `Bearer realm="memi"`)
			http.Error(w, "invalid or missing API token", http.StatusUnauthorized)
			return
		}
		actor = act
	case viewer(r) != nil:
		actor = viewer(r).Actor
	default:
		a.redirectToLogin(w, r)
		return
	}
	att, data, err := a.svc.GetAttachmentContent(r.Context(), actor, r.PathValue("id"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	disp := "attachment"
	if inlineSafe(att.ContentType) {
		disp = "inline"
	}
	h := w.Header()
	h.Set("Content-Type", att.ContentType)
	h.Set("X-Content-Type-Options", "nosniff")
	cd := mime.FormatMediaType(disp, map[string]string{"filename": att.Filename})
	if cd == "" {
		cd = disp
	}
	h.Set("Content-Disposition", cd)
	h.Set("Content-Length", strconv.Itoa(len(data)))
	h.Set("Cache-Control", "private, no-cache")
	_, _ = w.Write(data)
}
