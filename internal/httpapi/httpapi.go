// Package httpapi is Memi's plain JSON HTTP API (/api/v1) for clients that
// cannot speak MCP. It is a thin adapter over internal/core: decode, call
// core, encode. Authentication is the same bearer API token as MCP.
package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/Dash-AI-Tools/memi/internal/core"
	"github.com/Dash-AI-Tools/memi/internal/server"
)

const (
	maxJSONBody = 1 << 20 // 1 MB
	uploadSlack = 64 << 10
	fallbackMax = 50 << 20 // upload cap when MaxUploadBytes is unlimited
)

type api struct {
	svc *core.Service
}

// New returns the API handler. Mount it at /api/v1/ without stripping the
// prefix; every route requires "Authorization: Bearer <api token>".
func New(svc *core.Service) http.Handler {
	a := &api{svc: svc}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/me", a.authed(a.me))
	mux.HandleFunc("GET /api/v1/collections", a.authed(a.collections))
	mux.HandleFunc("GET /api/v1/collections/{collection}/types", a.authed(a.types))
	mux.HandleFunc("GET /api/v1/entries", a.authed(a.listEntries))
	mux.HandleFunc("POST /api/v1/entries", a.authed(a.createEntry))
	mux.HandleFunc("GET /api/v1/entries/{id}", a.authed(a.getEntry))
	mux.HandleFunc("PATCH /api/v1/entries/{id}", a.authed(a.updateEntry))
	mux.HandleFunc("DELETE /api/v1/entries/{id}", a.authed(a.deleteEntry))
	mux.HandleFunc("POST /api/v1/entries/{id}/attachments", a.authed(a.uploadAttachment))
	mux.HandleFunc("POST /api/v1/entries/{id}/annotations", a.authed(a.addAnnotation))
	mux.HandleFunc("DELETE /api/v1/annotations/{id}", a.authed(a.deleteAnnotation))
	mux.HandleFunc("GET /api/v1/attachments/{id}", a.authed(a.downloadAttachment))
	mux.HandleFunc("POST /api/v1/aggregate", a.authed(a.aggregate))
	mux.HandleFunc("/api/v1/", func(w http.ResponseWriter, r *http.Request) {
		// Authenticate first so that unknown paths do not reveal anything.
		if _, err := server.AuthenticateBearer(r.Context(), svc, r); err != nil {
			a.fail(w, r, err)
			return
		}
		a.fail(w, r, core.NewError(core.NotFound, "no such endpoint %s %s", r.Method, r.URL.Path))
	})
	return mux
}

// handlerFunc is an endpoint that runs as an authenticated actor.
type handlerFunc func(w http.ResponseWriter, r *http.Request, actor core.Actor)

// authed wraps an endpoint with bearer authentication and the JSON error shape.
func (a *api) authed(h handlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, err := server.AuthenticateBearer(r.Context(), a.svc, r)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		h(w, r.WithContext(server.WithActor(r.Context(), actor)), actor)
	}
}

type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Details map[string]string `json:"details"`
}

func errorCode(k core.Kind) string {
	switch k {
	case core.NotFound, core.Forbidden, core.Validation, core.Unauthorized, core.TooLarge, core.Conflict, core.RateLimited, core.Unavailable:
		return string(k)
	}
	return "internal"
}

// fail writes err in the JSON error shape; non-core errors are logged and
// reported as a generic internal error.
func (a *api) fail(w http.ResponseWriter, r *http.Request, err error) {
	var mbe *http.MaxBytesError
	if errors.As(err, &mbe) {
		err = core.NewError(core.TooLarge, "request body is larger than the allowed %d bytes", mbe.Limit)
	}
	status := core.HTTPStatus(err)
	body := errorBody{Error: errorDetail{Code: "internal", Message: "internal error; try again later", Details: map[string]string{}}}
	if ce, ok := core.AsError(err); ok {
		body.Error.Code, body.Error.Message = errorCode(ce.Kind), ce.Message
		if ce.Fields != nil {
			body.Error.Details = ce.Fields
		}
	} else {
		slog.Error("api request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	}
	if status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", `Bearer realm="memi"`)
	}
	writeJSON(w, status, body)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		slog.Error("api encode response", "err", err)
		status = http.StatusInternalServerError
		buf.Reset()
		buf.WriteString(`{"error":{"code":"internal","message":"internal error; try again later","details":{}}}` + "\n")
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

// decodeJSON reads a JSON object body of at most 1 MB into v. Unknown keys
// are rejected so that typos surface instead of being silently ignored.
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBody)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var mbe *http.MaxBytesError
		switch {
		case errors.As(err, &mbe):
			return err
		case errors.Is(err, io.EOF):
			return core.NewValidation("request body is empty; send a JSON object", map[string]string{"body": "is required"})
		}
		return core.NewValidation("invalid JSON body: "+err.Error(), map[string]string{"body": err.Error()})
	}
	if dec.More() {
		return core.NewValidation("invalid JSON body: unexpected data after the JSON object", map[string]string{"body": "send exactly one JSON object"})
	}
	return nil
}
