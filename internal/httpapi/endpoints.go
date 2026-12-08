package httpapi

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/Dash-AI-Tools/memi/internal/core"
)

func (a *api) me(w http.ResponseWriter, r *http.Request, actor core.Actor) {
	ctx := r.Context()
	u, err := a.svc.GetUser(ctx, actor.UserID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	def, err := a.svc.ResolveCollection(ctx, actor, "")
	if err != nil {
		a.fail(w, r, err)
		return
	}
	cols, err := a.svc.ListCollections(ctx, actor)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"name": u.Name, "email": u.Email, "token_name": actor.TokenName, "scope": actor.Scope,
		"default_collection": def.Slug, "collections": cols,
	})
}

func (a *api) collections(w http.ResponseWriter, r *http.Request, actor core.Actor) {
	cols, err := a.svc.ListCollections(r.Context(), actor)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"collections": cols})
}

func (a *api) types(w http.ResponseWriter, r *http.Request, actor core.Actor) {
	col, err := a.svc.GetCollection(r.Context(), actor, r.PathValue("collection"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	ts, err := a.svc.ListTypes(r.Context(), actor, col.ID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"collection": col.Slug, "currency": col.Currency, "types": ts})
}

// intParam parses an optional non-negative integer query parameter.
func intParam(q url.Values, name string) (int, error) {
	v := q.Get(name)
	if v == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0, core.NewValidation("invalid query parameter "+name, map[string]string{name: "must be a non-negative integer"})
	}
	return n, nil
}

// filterFromQuery maps GET /entries query parameters to the shared filter.
func filterFromQuery(q url.Values) (core.Filter, error) {
	f := core.Filter{
		Collection: q.Get("collection"), Query: q.Get("q"), Types: q["type"], Tags: q["tag"], Author: q.Get("author"), Assignee: q.Get("assignee"),
		Range: q.Get("range"), From: q.Get("from"), To: q.Get("to"), Sort: q.Get("sort"),
	}
	var err error
	if f.Limit, err = intParam(q, "limit"); err != nil {
		return f, err
	}
	f.Offset, err = intParam(q, "offset")
	return f, err
}

func (a *api) listEntries(w http.ResponseWriter, r *http.Request, actor core.Actor) {
	f, err := filterFromQuery(r.URL.Query())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	res, err := a.svc.Search(r.Context(), actor, f)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": res.Entries, "total": res.Total, "offset": f.Offset})
}

type createEntryBody struct {
	Collection string `json:"collection"`
	core.CreateEntryInput
}

func (a *api) createEntry(w http.ResponseWriter, r *http.Request, actor core.Actor) {
	var body createEntryBody
	if err := decodeJSON(w, r, &body); err != nil {
		a.fail(w, r, err)
		return
	}
	col, err := a.svc.ResolveCollection(r.Context(), actor, body.Collection)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	e, err := a.svc.CreateEntry(r.Context(), actor, col.ID, body.CreateEntryInput)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	w.Header().Set("Location", "/api/v1/entries/"+e.ID)
	writeJSON(w, http.StatusCreated, e)
}

// entryWithAttachments is the single-entry representation.
type entryDetail struct {
	core.Entry
	Attachments []core.Attachment `json:"attachments"`
	Annotations []core.Annotation `json:"annotations"`
}

func (a *api) getEntry(w http.ResponseWriter, r *http.Request, actor core.Actor) {
	e, err := a.svc.GetEntry(r.Context(), actor, r.PathValue("id"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	atts, err := a.svc.ListAttachments(r.Context(), actor, e.ID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	notes, err := a.svc.ListAnnotations(r.Context(), actor, e.ID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, entryDetail{Entry: *e, Attachments: atts, Annotations: notes})
}

type annotationBody struct {
	Text string `json:"text"`
}

func (a *api) addAnnotation(w http.ResponseWriter, r *http.Request, actor core.Actor) {
	var body annotationBody
	if err := decodeJSON(w, r, &body); err != nil {
		a.fail(w, r, err)
		return
	}
	n, err := a.svc.AddAnnotation(r.Context(), actor, r.PathValue("id"), body.Text)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, n)
}

func (a *api) deleteAnnotation(w http.ResponseWriter, r *http.Request, actor core.Actor) {
	if err := a.svc.DeleteAnnotation(r.Context(), actor, r.PathValue("id")); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) updateEntry(w http.ResponseWriter, r *http.Request, actor core.Actor) {
	var in core.UpdateEntryInput
	if err := decodeJSON(w, r, &in); err != nil {
		a.fail(w, r, err)
		return
	}
	e, err := a.svc.UpdateEntry(r.Context(), actor, r.PathValue("id"), in)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, e)
}

func (a *api) deleteEntry(w http.ResponseWriter, r *http.Request, actor core.Actor) {
	if err := a.svc.DeleteEntry(r.Context(), actor, r.PathValue("id")); err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) aggregate(w http.ResponseWriter, r *http.Request, actor core.Actor) {
	var req core.AggregateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		a.fail(w, r, err)
		return
	}
	res, err := a.svc.Aggregate(r.Context(), actor, req)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
