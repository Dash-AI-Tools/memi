package web

import (
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Dash-AI-Tools/memi/internal/core"
)

func (a *App) typeRoutes() {
	a.coll("GET /app/c/{slug}/types", core.RoleViewer, a.typesPage)
	a.coll("GET /app/c/{slug}/types/new", core.RoleEditor, a.typeNewPage)
	a.coll("POST /app/c/{slug}/types/new", core.RoleEditor, a.typeCreate)
	a.coll("GET /app/c/{slug}/types/{key}/edit", core.RoleEditor, a.typeEditPage)
	a.coll("POST /app/c/{slug}/types/{key}/edit", core.RoleEditor, a.typeUpdate)
	a.coll("POST /app/c/{slug}/types/{key}/delete", core.RoleEditor, a.typeDelete)
}

var kindOptions = []Option{
	{"text", "Text"}, {"longtext", "Long text"}, {"number", "Number"}, {"money", "Money"},
	{"date", "Date"}, {"datetime", "Date and time"}, {"boolean", "Yes / no"},
	{"select", "Choice (one)"}, {"multiselect", "Choices (several)"}, {"person", "Person"}, {"url", "Link"},
}

// typeRow is one editable field row of the type form.
type typeRow struct {
	I                                   int
	Key, Label, Kind, Options, Currency string
	Required, Existing, Remove          bool
	Err                                 string
}

func (r typeRow) blank() bool {
	return !r.Existing && r.Key == "" && r.Label == "" && r.Options == "" && r.Currency == ""
}

func rowsFromType(t *core.EntryType) []typeRow {
	rows := make([]typeRow, 0, len(t.Fields))
	for _, f := range t.Fields {
		rows = append(rows, typeRow{Key: f.Key, Label: f.Label, Kind: string(f.Kind), Options: strings.Join(f.Options, ", "),
			Currency: f.Currency, Required: f.Required, Existing: true})
	}
	return rows
}

// parseTypeRows reads fields_<i>_<name> inputs in index order.
func parseTypeRows(r *http.Request) []typeRow {
	byIdx := map[int]*typeRow{}
	for k, v := range r.PostForm {
		parts := strings.SplitN(k, "_", 3)
		if len(parts) != 3 || parts[0] != "fields" || len(v) == 0 {
			continue
		}
		i, err := strconv.Atoi(parts[1])
		if err != nil || i < 0 || i > 500 {
			continue
		}
		row := byIdx[i]
		if row == nil {
			row = &typeRow{}
			byIdx[i] = row
		}
		val := strings.TrimSpace(v[0])
		switch parts[2] {
		case "key":
			row.Key = val
		case "label":
			row.Label = val
		case "kind":
			row.Kind = val
		case "options":
			row.Options = val
		case "currency":
			row.Currency = val
		case "required":
			row.Required = true
		case "existing":
			row.Existing = true
		case "remove":
			row.Remove = true
		}
	}
	idx := make([]int, 0, len(byIdx))
	for i := range byIdx {
		idx = append(idx, i)
	}
	sort.Ints(idx)
	rows := make([]typeRow, 0, len(idx))
	for _, i := range idx {
		if row := byIdx[i]; !row.blank() {
			if row.Kind == "" {
				row.Kind = "text"
			}
			rows = append(rows, *row)
		}
	}
	return rows
}

// fieldDefs returns the definitions to save (skipping removed rows) and, for
// each, the index of its row.
func fieldDefs(rows []typeRow) ([]core.FieldDef, []int) {
	defs := []core.FieldDef{}
	pos := []int{}
	for i, r := range rows {
		if r.Remove {
			continue
		}
		defs = append(defs, core.FieldDef{Key: r.Key, Label: r.Label, Kind: core.FieldKind(r.Kind), Required: r.Required,
			Options: splitList(r.Options), Currency: r.Currency})
		pos = append(pos, i)
	}
	return defs, pos
}

var rowIdxRE = regexp.MustCompile(`^fields\[(\d+)\]`)

// applyTypeErrors puts core's field errors next to the right row or input.
func applyTypeErrors(f *Form, rows []typeRow, pos []int, err error) bool {
	e, ok := core.AsError(err)
	if !ok {
		return false
	}
	if len(e.Fields) == 0 {
		f.Message = e.Message
		return true
	}
	f.Message = "Please fix the problems below."
	var extra []string
	keys := make([]string, 0, len(e.Fields))
	for k := range e.Fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		msg := e.Fields[k]
		row := -1
		if m := rowIdxRE.FindStringSubmatch(k); m != nil {
			n, _ := strconv.Atoi(m[1])
			if n < len(pos) {
				row = pos[n]
			}
		} else if rest, ok := strings.CutPrefix(k, "fields."); ok {
			key, _, _ := strings.Cut(rest, ".")
			for _, p := range pos {
				if rows[p].Key == key {
					row = p
				}
			}
		}
		switch {
		case row >= 0:
			if rows[row].Err != "" {
				rows[row].Err += " "
			}
			rows[row].Err += upperFirst(msg)
		case k == "key" || k == "name" || k == "description" || k == "icon" || k == "color" || k == "date_field" || k == "fields":
			f.Errors[k] = msg
		default:
			extra = append(extra, k+": "+msg)
		}
	}
	if len(extra) > 0 {
		f.Message += " " + strings.Join(extra, "; ")
	}
	return true
}

// padRows renumbers rows and appends blank ones so the form works without JS.
func padRows(rows []typeRow, blanks int) []typeRow {
	for i := 0; i < blanks; i++ {
		rows = append(rows, typeRow{Kind: "text"})
	}
	for i := range rows {
		rows[i].I = i
	}
	return rows
}

func (a *App) typesPage(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	types, err := a.svc.ListTypes(r.Context(), viewer(r).Actor, c.ID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "types.html", Data{"Title": "Entry types", "Nav": "types", "Types": types, "CanEdit": canEdit(c.Role)})
}

func (a *App) renderTypeForm(w http.ResponseWriter, r *http.Request, status int, t *core.EntryType, f *Form, rows []typeRow) {
	title := "New entry type"
	if t != nil {
		title = "Edit " + t.Name
	}
	a.render(w, r, status, "type_form.html", Data{
		"Title": title, "Nav": "types", "Form": f, "Type": t, "Rows": rows, "Kinds": kindOptions,
		"NextRow": len(rows), "Blank": typeRow{Kind: "text"},
	})
}

func (a *App) typeNewPage(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	f := newForm(map[string]string{"icon": "📌"})
	a.renderTypeForm(w, r, http.StatusOK, nil, f, padRows(nil, 3))
}

func (a *App) typeCreate(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	f := formFrom(r)
	rows := parseTypeRows(r)
	defs, pos := fieldDefs(rows)
	_, err := a.svc.CreateType(r.Context(), viewer(r).Actor, c.ID, core.TypeInput{
		Key: f.Val("key"), Name: f.Val("name"), Description: f.Val("description"), Icon: f.Val("icon"),
		Color: f.Val("color"), DateField: f.Val("date_field"), Fields: defs,
	})
	if err != nil {
		if applyTypeErrors(f, rows, pos, err) {
			a.renderTypeForm(w, r, formStatus(err), nil, f, padRows(rows, 1))
			return
		}
		a.fail(w, r, err)
		return
	}
	a.flash(w, "ok", "Type created.")
	a.redirect(w, r, collPath(c, "types"))
}

func (a *App) typeEditPage(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	t, err := a.svc.GetType(r.Context(), viewer(r).Actor, c.ID, r.PathValue("key"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	f := newForm(map[string]string{"name": t.Name, "description": t.Description, "icon": t.Icon,
		"color": t.Color, "date_field": t.DateField})
	a.renderTypeForm(w, r, http.StatusOK, t, f, padRows(rowsFromType(t), 2))
}

func (a *App) typeUpdate(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	t, err := a.svc.GetType(r.Context(), viewer(r).Actor, c.ID, r.PathValue("key"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	f := formFrom(r)
	rows := parseTypeRows(r)
	defs, pos := fieldDefs(rows)
	name, desc, icon, color, df := f.Val("name"), f.Val("description"), f.Val("icon"), f.Val("color"), f.Val("date_field")
	_, err = a.svc.UpdateType(r.Context(), viewer(r).Actor, c.ID, t.Key, core.TypeUpdate{
		Name: &name, Description: &desc, Icon: &icon, Color: &color, DateField: &df, Fields: &defs,
	})
	if err != nil {
		if applyTypeErrors(f, rows, pos, err) {
			a.renderTypeForm(w, r, formStatus(err), t, f, padRows(rows, 1))
			return
		}
		a.fail(w, r, err)
		return
	}
	a.flash(w, "ok", "Type saved. Existing entries keep their stored values.")
	a.redirect(w, r, collPath(c, "types"))
}

func (a *App) typeDelete(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	if err := a.svc.DeleteType(r.Context(), viewer(r).Actor, c.ID, r.PathValue("key")); err != nil {
		if ce, ok := core.AsError(err); ok && ce.Kind == core.Conflict {
			a.flash(w, "error", ce.Error())
			a.redirect(w, r, collPath(c, "types"))
			return
		}
		a.fail(w, r, err)
		return
	}
	a.flash(w, "ok", "Type deleted.")
	a.redirect(w, r, collPath(c, "types"))
}
