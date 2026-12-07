package httpapi

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/Dash-AI-Tools/memi/internal/core"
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

// inlineSafe reports content types a browser may render inline without
// being able to run script. SVG is excluded because it can carry scripts.
func inlineSafe(ct string) bool {
	switch {
	case ct == "application/pdf":
		return true
	case strings.HasPrefix(ct, "image/"):
		return ct != "image/svg+xml"
	}
	return false
}

func (a *api) downloadAttachment(w http.ResponseWriter, r *http.Request, actor core.Actor) {
	at, content, err := a.svc.GetAttachmentContent(r.Context(), actor, r.PathValue("id"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	ct := "application/octet-stream"
	if mt, _, err := mime.ParseMediaType(at.ContentType); err == nil {
		ct = mt
	}
	disposition := "attachment"
	if inlineSafe(ct) {
		disposition = "inline"
	}
	cd := mime.FormatMediaType(disposition, map[string]string{"filename": at.Filename})
	if cd == "" {
		cd = disposition
	}
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("Content-Disposition", cd)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	h.Set("Cache-Control", "private, max-age=3600")
	h.Set("Content-Length", strconv.Itoa(len(content)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(content)
	}
}
