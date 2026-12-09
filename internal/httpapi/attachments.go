package httpapi

import (
	"errors"
	"io"
	"net/http"

	"github.com/Dash-AI-Tools/memi/internal/core"
	"github.com/Dash-AI-Tools/memi/internal/server"
)

func (a *api) uploadAttachment(w http.ResponseWriter, r *http.Request, actor core.Actor) {
	max := a.svc.Config().MaxUploadBytes
	if max <= 0 {
		max = fallbackMax
	}
	r.Body = http.MaxBytesReader(w, r.Body, max+uploadSlack)
	mr, err := r.MultipartReader()
	if err != nil {
		a.fail(w, r, core.NewValidation("send multipart/form-data with the file in the \"file\" field, e.g. curl -F file=@receipt.pdf",
			map[string]string{"file": "multipart/form-data body required"}))
		return
	}
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			a.fail(w, r, uploadError(err))
			return
		}
		if part.FormName() != "file" {
			_ = part.Close()
			continue
		}
		data, err := io.ReadAll(io.LimitReader(part, max+1))
		if err != nil {
			a.fail(w, r, uploadError(err))
			return
		}
		at, err := a.svc.AddAttachment(r.Context(), actor, r.PathValue("id"), part.FileName(), part.Header.Get("Content-Type"), data)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		w.Header().Set("Location", "/api/v1/attachments/"+at.ID)
		writeJSON(w, http.StatusCreated, at)
		return
	}
	a.fail(w, r, core.NewValidation("no file received: put the file in the multipart field named \"file\"",
		map[string]string{"file": "is required"}))
}

func uploadError(err error) error {
	var mbe *http.MaxBytesError
	if errors.As(err, &mbe) {
		return err // rendered as too_large by fail
	}
	return core.NewValidation("could not read the upload: "+err.Error(), map[string]string{"file": "malformed multipart body"})
}

func (a *api) downloadAttachment(w http.ResponseWriter, r *http.Request, actor core.Actor) {
	at, body, err := a.svc.GetAttachmentContent(r.Context(), actor, r.PathValue("id"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	server.ServeAttachment(w, r, at, body)
}
