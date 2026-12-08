package web

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Dash-AI-Tools/memi/internal/core"
)

func (a *App) entryRoutes() {
	a.coll("GET /app/c/{slug}/entries/new", core.RoleEditor, a.entryNewPage)
	a.coll("POST /app/c/{slug}/entries/new", core.RoleEditor, a.entryCreate)
	a.coll("GET /app/c/{slug}/entries/{id}", core.RoleViewer, a.entryDetail)
	a.coll("GET /app/c/{slug}/entries/{id}/edit", core.RoleEditor, a.entryEditPage)
	a.coll("POST /app/c/{slug}/entries/{id}/edit", core.RoleEditor, a.entryUpdate)
	a.coll("POST /app/c/{slug}/entries/{id}/delete", core.RoleEditor, a.entryDelete)
	a.coll("POST /app/c/{slug}/entries/{id}/notes", core.RoleEditor, a.noteCreate)
	a.coll("POST /app/c/{slug}/entries/{id}/notes/{note}/delete", core.RoleViewer, a.noteDelete)
	a.attachmentRoutes()
}

// Input names of the fixed entry inputs. Type fields are prefixed "f_" so they
// can never collide with these.
var reservedInputs = map[string]bool{"title": true, "body": true, "tags": true, "type": true, "date": true, "assignees": true}

// assigneeChoice is one checkbox of the "Assigned to" picker.
type assigneeChoice struct {
	Value, Label, Sub string
	Checked           bool
}

// assigneePicker is the entry form's "Assigned to" control: members, then agents.
type assigneePicker struct {
	People, Agents []assigneeChoice
}

func newAssigneePicker(members []core.Member, agents []core.Agent, selected []string) assigneePicker {
	on := map[string]bool{}
	for _, v := range selected {
		on[v] = true
	}
	var p assigneePicker
	for _, m := range members {
		p.People = append(p.People, assigneeChoice{Value: m.UserID, Label: m.Name, Checked: on[m.UserID]})
	}
	for _, ag := range agents {
		v := "agent:" + ag.ID
		p.Agents = append(p.Agents, assigneeChoice{Value: v, Label: ag.Name, Sub: ag.OwnerName + "'s agent", Checked: on[v]})
	}
	return p
}

// assigneeRefs are the picker values of an entry's current assignees.
func assigneeRefs(e *core.Entry) []string {
	out := make([]string, len(e.Assignees))
	for i, a := range e.Assignees {
		out[i] = a.Ref()
	}
	return out
}

// entryPeople loads what the entry form needs to pick people and agents.
func (a *App) entryPeople(r *http.Request, c *core.Collection) ([]core.Member, []core.Agent, error) {
	ctx, actor := r.Context(), viewer(r).Actor
	members, err := a.svc.ListMembers(ctx, actor, c.ID)
	if err != nil {
		return nil, nil, err
	}
	agents, err := a.svc.ListAgents(ctx, actor, c.ID)
	return members, agents, err
}

// formField is one input generated from a type field.
type formField struct {
	Def      core.FieldDef
	Name     string
	Value    string
	Selected map[string]bool // multiselect
	Checked  bool            // boolean
	Err      string
	Options  []Option // person: members
	Hint     string
}

func (f formField) Has(opt string) bool { return f.Selected[opt] }

// entryFormFields builds the inputs of t, filled from src (a lookup of
// submitted or stored values by input name).
func entryFormFields(t *core.EntryType, c *core.Collection, members []core.Member, src func(string) []string) []formField {
	out := make([]formField, 0, len(t.Fields))
	for _, d := range t.Fields {
		ff := formField{Def: d, Name: "f_" + d.Key}
		if ff.Def.Label == "" {
			ff.Def.Label = humanKey(d.Key)
		}
		vals := src(ff.Name)
		if len(vals) > 0 {
			ff.Value = vals[0]
		}
		switch d.Kind {
		case core.KindBoolean:
			ff.Checked = ff.Value == "true" || ff.Value == "on"
		case core.KindMultiSelect:
			ff.Selected = map[string]bool{}
			for _, v := range vals {
				ff.Selected[v] = true
			}
		case core.KindPerson:
			ff.Options = memberOptions(members, "Nobody")
		case core.KindMoney:
			cur := d.Currency
			if cur == "" {
				cur = c.Currency
			}
			ff.Hint = "Amount in " + cur + ", as a plain number such as 42.50"
		case core.KindDateTime:
			ff.Hint = "Time in " + c.Timezone
		}
		out = append(out, ff)
	}
	return out
}

// entryStored converts a stored entry into form input values.
func entryStored(e *core.Entry, t *core.EntryType, c *core.Collection) func(string) []string {
	loc := c.Location()
	m := map[string][]string{
		"title": {e.Title}, "body": {e.Body}, "tags": {strings.Join(e.Tags, ", ")},
	}
	if t.DateField == "" {
		m["date"] = []string{e.At.In(loc).Format("2006-01-02T15:04")}
	}
	for _, d := range t.Fields {
		v, ok := e.Data[d.Key]
		if !ok || v == nil {
			continue
		}
		name := "f_" + d.Key
		switch d.Kind {
		case core.KindNumber, core.KindMoney:
			if n, ok := toNum(v); ok {
				m[name] = []string{strconv.FormatFloat(n, 'f', -1, 64)}
			}
		case core.KindDateTime:
			if ts, err := time.Parse(time.RFC3339, strings.TrimSpace(asString(v))); err == nil {
				m[name] = []string{ts.In(loc).Format("2006-01-02T15:04")}
			}
		case core.KindBoolean:
			if b, ok := v.(bool); ok && b {
				m[name] = []string{"true"}
			}
		case core.KindMultiSelect:
			if xs, ok := v.([]any); ok {
				for _, x := range xs {
					m[name] = append(m[name], asString(x))
				}
			}
		default:
			m[name] = []string{asString(v)}
		}
	}
	return func(k string) []string { return m[k] }
}

func asString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

// entryData converts posted values into the data map core expects. On create
// empty fields are omitted; on update they are sent empty so core clears them.
func entryData(t *core.EntryType, r *http.Request, clear bool) map[string]any {
	data := map[string]any{}
	for _, d := range t.Fields {
		name := "f_" + d.Key
		vals := r.PostForm[name]
		switch d.Kind {
		case core.KindBoolean:
			data[d.Key] = len(vals) > 0 && (vals[0] == "true" || vals[0] == "on")
		case core.KindMultiSelect:
			if len(vals) > 0 {
				data[d.Key] = append([]string{}, vals...)
			} else if clear {
				data[d.Key] = []string{}
			}
		default:
			v := ""
			if len(vals) > 0 {
				v = strings.TrimSpace(vals[0])
			}
			if v != "" || clear {
				data[d.Key] = v
			}
		}
	}
	return data
}

// applyEntryErrors maps core's field keys onto input names and shows anything
// without an input in the form message.
func applyEntryErrors(f *Form, fields []formField, t *core.EntryType, err error) bool {
	e, ok := core.AsError(err)
	if !ok {
		return false
	}
	if len(e.Fields) == 0 {
		f.Message = e.Message
		return true
	}
	byKey := map[string]int{}
	for i, ff := range fields {
		byKey[ff.Def.Key] = i
	}
	f.Message = "Please fix the problems below."
	var extra []string
	for k, msg := range e.Fields {
		if reservedInputs[k] {
			f.Errors[k] = msg
			continue
		}
		if i, ok := byKey[k]; ok {
			fields[i].Err = msg
			continue
		}
		extra = append(extra, k+": "+msg)
	}
	if len(extra) > 0 {
		f.Message += " " + strings.Join(extra, "; ")
	}
	return true
}

func (a *App) entryFormData(c *core.Collection, t *core.EntryType, picker assigneePicker, f *Form, fields []formField, e *core.Entry) Data {
	d := Data{
		"Nav": "feed", "Form": f, "Type": t, "Fields": fields, "Entry": e,
		"ShowDate": t.DateField == "", "Assign": picker,
	}
	if e == nil {
		d["Title"] = "New " + strings.ToLower(t.Name)
		d["Action"] = collPath(c, "entries", "new") + "?type=" + t.Key
		d["Cancel"] = collPath(c)
	} else {
		d["Title"] = "Edit entry"
		d["Action"] = collPath(c, "entries", e.ID, "edit")
		d["Cancel"] = collPath(c, "entries", e.ID)
	}
	return d
}

func (a *App) entryNewPage(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	ctx, actor := r.Context(), viewer(r).Actor
	key := strings.TrimSpace(r.URL.Query().Get("type"))
	if key == "" {
		types, err := a.svc.ListTypes(ctx, actor, c.ID)
		if err != nil {
			a.fail(w, r, err)
			return
		}
		a.render(w, r, http.StatusOK, "entry_pick.html", Data{"Title": "New entry", "Nav": "feed", "Types": types})
		return
	}
	t, err := a.svc.GetType(ctx, actor, c.ID, key)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	members, agents, err := a.entryPeople(r, c)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	f := newForm(nil)
	empty := func(string) []string { return nil }
	fields := entryFormFields(t, c, members, empty)
	// A new entry starts "now" in the collection timezone when the type has no date field.
	if t.DateField == "" {
		f.Values["date"] = time.Now().In(c.Location()).Format("2006-01-02T15:04")
	}
	a.render(w, r, http.StatusOK, "entry_form.html", a.entryFormData(c, t, newAssigneePicker(members, agents, nil), f, fields, nil))
}

func (a *App) entryCreate(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	ctx, actor := r.Context(), viewer(r).Actor
	f := formFrom(r)
	t, err := a.svc.GetType(ctx, actor, c.ID, r.FormValue("type"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	members, agents, err := a.entryPeople(r, c)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	fields := entryFormFields(t, c, members, func(n string) []string { return r.PostForm[n] })
	assignees := r.PostForm["assignees"]
	e, err := a.svc.CreateEntry(ctx, actor, c.ID, core.CreateEntryInput{
		Type: t.Key, Title: f.Val("title"), Body: f.Val("body"),
		Data: entryData(t, r, false), Tags: splitList(f.Val("tags")), Date: f.Val("date"), Assignees: assignees,
	})
	if err != nil {
		if applyEntryErrors(f, fields, t, err) {
			a.render(w, r, formStatus(err), "entry_form.html", a.entryFormData(c, t, newAssigneePicker(members, agents, assignees), f, fields, nil))
			return
		}
		a.fail(w, r, err)
		return
	}
	a.flash(w, "ok", "Entry saved.")
	a.redirect(w, r, collPath(c, "entries", e.ID))
}

// entryInCollection loads an entry and 404s when it belongs elsewhere.
func (a *App) entryInCollection(r *http.Request, c *core.Collection) (*core.Entry, error) {
	e, err := a.svc.GetEntry(r.Context(), viewer(r).Actor, r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	if e.CollectionID != c.ID {
		return nil, core.NewError(core.NotFound, "entry not found")
	}
	return e, nil
}

func (a *App) entryDetail(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	e, err := a.entryInCollection(r, c)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.renderEntry(w, r, c, e, http.StatusOK, newForm(nil))
}

// noteView is one note on the entry page.
type noteView struct {
	core.Annotation
	By, When  string
	CanDelete bool
}

// renderEntry shows the entry page; noteForm carries the add-note input and
// its errors.
func (a *App) renderEntry(w http.ResponseWriter, r *http.Request, c *core.Collection, e *core.Entry, status int, noteForm *Form) {
	ctx, actor := r.Context(), viewer(r).Actor
	t, err := a.svc.GetType(ctx, actor, c.ID, e.Type)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	atts, err := a.svc.ListAttachments(ctx, actor, e.ID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	var vals []fieldVal
	for _, d := range t.Fields {
		if fv, ok := formatField(d, *e, c); ok {
			vals = append(vals, fv)
		}
	}
	loc := c.Location()
	type attView struct {
		core.Attachment
		Path, Size string
		Image      bool
		When       string
	}
	avs := make([]attView, 0, len(atts))
	for _, at := range atts {
		avs = append(avs, attView{Attachment: at, Path: "/files/" + at.ID, Size: humanSize(at.SizeBytes),
			Image: isImage(at.ContentType), When: formatDateTimeIn(at.CreatedAt, loc)})
	}
	notes, err := a.svc.ListAnnotations(ctx, actor, e.ID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	nvs := make([]noteView, 0, len(notes))
	for _, n := range notes {
		who := n.AuthorName
		if who == "" {
			who = "a former member"
		}
		nvs = append(nvs, noteView{Annotation: n, By: who + " via " + n.CreatedVia, When: formatDateTimeIn(n.CreatedAt, loc),
			CanDelete: n.CreatedBy == actor.UserID || c.Role == core.RoleOwner})
	}
	updated := ""
	if e.UpdatedAt.Sub(e.CreatedAt) > time.Minute {
		who := e.UpdatedByName
		if who == "" {
			who = "someone"
		}
		updated = who + " on " + formatDateTimeIn(e.UpdatedAt, loc)
	}
	a.render(w, r, status, "entry.html", Data{
		"Title": entryTitle(*e), "Nav": "feed", "Entry": e, "Type": t, "Values": vals,
		"When": formatAt(*e, t, loc), "Created": formatDateTimeIn(e.CreatedAt, loc), "Updated": updated,
		"By": attribution(*e), "Attachments": avs, "MaxUpload": maxUploadText(a.svc.Config().MaxUploadBytes),
		"CanEdit": canEdit(c.Role), "Notes": nvs, "NoteForm": noteForm,
	})
}

func (a *App) noteCreate(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	e, err := a.entryInCollection(r, c)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	f := formFrom(r)
	if _, err := a.svc.AddAnnotation(r.Context(), viewer(r).Actor, e.ID, f.Val("text")); err != nil {
		if f.Apply(err) {
			a.renderEntry(w, r, c, e, formStatus(err), f)
			return
		}
		a.fail(w, r, err)
		return
	}
	a.flash(w, "ok", "Note added.")
	a.redirect(w, r, collPath(c, "entries", e.ID)+"#notes")
}

func (a *App) noteDelete(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	e, err := a.entryInCollection(r, c)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if err := a.svc.DeleteAnnotation(r.Context(), viewer(r).Actor, r.PathValue("note")); err != nil {
		a.fail(w, r, err)
		return
	}
	a.flash(w, "ok", "Note deleted.")
	a.redirect(w, r, collPath(c, "entries", e.ID)+"#notes")
}

func (a *App) entryEditPage(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	ctx, actor := r.Context(), viewer(r).Actor
	e, err := a.entryInCollection(r, c)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	t, err := a.svc.GetType(ctx, actor, c.ID, e.Type)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	members, agents, err := a.entryPeople(r, c)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	src := entryStored(e, t, c)
	f := newForm(map[string]string{"title": first(src("title")), "body": first(src("body")),
		"tags": first(src("tags")), "date": first(src("date"))})
	a.render(w, r, http.StatusOK, "entry_form.html", a.entryFormData(c, t, newAssigneePicker(members, agents, assigneeRefs(e)), f,
		entryFormFields(t, c, members, src), e))
}

func first(v []string) string {
	if len(v) == 0 {
		return ""
	}
	return v[0]
}

func (a *App) entryUpdate(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	ctx, actor := r.Context(), viewer(r).Actor
	e, err := a.entryInCollection(r, c)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	t, err := a.svc.GetType(ctx, actor, c.ID, e.Type)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	members, agents, err := a.entryPeople(r, c)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	f := formFrom(r)
	fields := entryFormFields(t, c, members, func(n string) []string { return r.PostForm[n] })
	title, body := f.Val("title"), f.Val("body")
	tags := splitList(f.Val("tags"))
	// The form always shows the whole picker, so what is posted is the full set.
	assignees := append([]string{}, r.PostForm["assignees"]...)
	in := core.UpdateEntryInput{Title: &title, Body: &body, Tags: &tags, Data: entryData(t, r, true), Assignees: &assignees}
	// Only send the primary date when the user changed it, so saving does not
	// round the stored instant to the minute.
	if t.DateField == "" {
		if d := f.Val("date"); d != "" && d != first(entryStored(e, t, c)("date")) {
			in.Date = &d
		}
	}
	if _, err := a.svc.UpdateEntry(ctx, actor, e.ID, in); err != nil {
		if applyEntryErrors(f, fields, t, err) {
			a.render(w, r, formStatus(err), "entry_form.html", a.entryFormData(c, t, newAssigneePicker(members, agents, assignees), f, fields, e))
			return
		}
		a.fail(w, r, err)
		return
	}
	a.flash(w, "ok", "Entry updated.")
	a.redirect(w, r, collPath(c, "entries", e.ID))
}

func (a *App) entryDelete(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	e, err := a.entryInCollection(r, c)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if err := a.svc.DeleteEntry(r.Context(), viewer(r).Actor, e.ID); err != nil {
		a.fail(w, r, err)
		return
	}
	a.flash(w, "ok", "Entry deleted.")
	a.redirect(w, r, collPath(c))
}

func maxUploadText(n int64) string {
	if n <= 0 {
		return ""
	}
	return humanSize(n)
}
