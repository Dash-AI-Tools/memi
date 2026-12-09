package server

import (
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/Dash-AI-Tools/memi/internal/core"
)

// InlineSafe reports whether a content type may be displayed in the browser
// rather than downloaded: PDF and raster images. SVG and HTML can run script,
// so they are always downloaded.
func InlineSafe(ct string) bool {
	switch strings.ToLower(ct) {
	case "application/pdf", "image/png", "image/jpeg", "image/gif", "image/webp", "image/avif", "image/bmp":
		return true
	}
	return false
}

// ServeAttachment writes an attachment download for the web app and the REST
// API, with the same headers wherever the bytes are stored, and closes body.
// Callers have already authorized the request.
func ServeAttachment(w http.ResponseWriter, r *http.Request, at *core.Attachment, body io.ReadCloser) {
	defer body.Close()
	ct := "application/octet-stream"
	if mt, _, err := mime.ParseMediaType(at.ContentType); err == nil {
		ct = mt
	}
	disposition := "attachment"
	if InlineSafe(ct) {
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
	// Revalidate every time: access can be revoked and attachments deleted.
	h.Set("Cache-Control", "private, no-cache")
	h.Set("Content-Length", strconv.FormatInt(at.SizeBytes, 10))
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	if _, err := io.Copy(w, body); err != nil {
		slog.Warn("attachment download interrupted", "attachment", at.ID, "err", err)
	}
}
