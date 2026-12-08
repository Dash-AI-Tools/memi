package web

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Dash-AI-Tools/memi/internal/core"
)

type whereRow struct{ Field, Op, Value string }

func (w whereRow) blank() bool { return w.Field == "" && w.Value == "" }

// viewForm is one view as edited in the dashboard form (all text).
type viewForm struct {
	I                                                 int
	Title, Kind, Width                                string
	Types                                             []string
	Range, From, To, Tags, Query, Author, Sort, Limit string
	Assignee                                          string
	Columns, Op, Field, GroupBy                       string
	Where                                             []whereRow
	Remove                                            bool
	Err                                               string
	Spare                                             bool // the padded blank view at the end of a non-empty form
	AuthorOpts, AssigneeOpts                          []Option
}

func (v viewForm) HasType(k string) bool {
	for _, t := range v.Types {
		if t == k {
			return true
		}
	}
	return false
}

func (v viewForm) blank() bool {
	if v.Title != "" || len(v.Types) > 0 || v.Range != "" || v.From != "" || v.To != "" || v.Tags != "" || v.Query != "" ||
		v.Author != "" || v.Assignee != "" || v.Sort != "" || v.Limit != "" || v.Columns != "" || v.Op != "" || v.Field != "" || v.GroupBy != "" {
		return false
	}
	for _, w := range v.Where {
		if !w.blank() {
			return false
		}
	}
	return true
}

func newViewForm() viewForm { return viewForm{Kind: core.ViewList, Width: core.WidthFull} }

func fromView(v core.View) viewForm {
	vf := viewForm{
		Title: v.Title, Kind: v.Kind, Width: v.Width, Types: v.Filter.Types, Range: v.Filter.Range, From: v.Filter.From,
		To: v.Filter.To, Tags: strings.Join(v.Filter.Tags, ", "), Query: v.Filter.Query, Author: v.Filter.Author,
		Assignee: v.Filter.Assignee,
		Sort:     v.Filter.Sort, Columns: strings.Join(v.Columns, ", "), Op: v.Op, Field: v.Field, GroupBy: v.GroupBy,
	}
	if vf.Width == "" {
		vf.Width = core.WidthFull
	}
	if v.Limit > 0 {
		vf.Limit = strconv.Itoa(v.Limit)
	}
	for _, w := range v.Filter.Where {
		val := ""
		if w.Value != nil {
			val = fmt.Sprint(w.Value)
		}
		vf.Where = append(vf.Where, whereRow{Field: w.Field, Op: w.Op, Value: val})
	}
	return vf
}

// toView converts form text into a core view; msg describes input that cannot
// be converted at all.
func (v viewForm) toView() (core.View, string) {
	out := core.View{
		Title: strings.TrimSpace(v.Title), Kind: v.Kind, Width: v.Width, Columns: splitList(v.Columns),
		Op: v.Op, Field: strings.TrimSpace(v.Field), GroupBy: strings.TrimSpace(v.GroupBy),
		Filter: core.Filter{Types: v.Types, Range: v.Range, From: strings.TrimSpace(v.From), To: strings.TrimSpace(v.To),
			Tags: splitList(v.Tags), Query: strings.TrimSpace(v.Query), Author: v.Author,
			Assignee: v.Assignee, Sort: v.Sort},
	}
	msg := ""
	if s := strings.TrimSpace(v.Limit); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 {
			msg = "limit must be a whole number"
		}
		out.Limit = n
	}
	for _, w := range v.Where {
		if w.blank() {
			continue
		}
		wh := core.Where{Field: strings.TrimSpace(w.Field), Op: w.Op}
		if w.Op != "exists" && w.Op != "not_exists" {
			wh.Value = strings.TrimSpace(w.Value)
		}
		out.Filter.Where = append(out.Filter.Where, wh)
	}
	return out, msg
}

var whereOpOptions = []Option{
	{"eq", "is"}, {"neq", "is not"}, {"gt", "greater than"}, {"gte", "at least"}, {"lt", "less than"},
	{"lte", "at most"}, {"contains", "contains"}, {"exists", "has a value"}, {"not_exists", "has no value"},
}

// parseViewForms reads v.<i>.<name> and v.<i>.w.<j>.<name> inputs in index order,
// dropping entirely blank views.
func parseViewForms(r *http.Request) []viewForm {
	views := map[int]*viewForm{}
	wheres := map[[2]int]*whereRow{}
	get := func(i int) *viewForm {
		if views[i] == nil {
			vf := newViewForm()
			views[i] = &vf
		}
		return views[i]
	}
	for k, vals := range r.PostForm {
		parts := strings.Split(k, ".")
		if len(parts) < 3 || parts[0] != "v" || len(vals) == 0 {
			continue
		}
		i, err := strconv.Atoi(parts[1])
		if err != nil || i < 0 || i > 200 {
			continue
		}
		vf := get(i)
		val := strings.TrimSpace(vals[0])
		if len(parts) == 5 && parts[2] == "w" {
			j, err := strconv.Atoi(parts[3])
			if err != nil || j < 0 || j > 200 {
				continue
			}
			w := wheres[[2]int{i, j}]
			if w == nil {
				w = &whereRow{Op: "eq"}
				wheres[[2]int{i, j}] = w
			}
			switch parts[4] {
			case "field":
				w.Field = val
			case "op":
				w.Op = val
			case "value":
				w.Value = val
			}
			continue
		}
		if len(parts) != 3 {
			continue
		}
		switch parts[2] {
		case "title":
			vf.Title = val
		case "kind":
			vf.Kind = val
		case "width":
			vf.Width = val
		case "types":
			for _, t := range vals {
				vf.Types = append(vf.Types, strings.TrimSpace(t))
			}
		case "range":
			vf.Range = val
		case "from":
			vf.From = val
		case "to":
			vf.To = val
		case "tags":
			vf.Tags = val
		case "query":
			vf.Query = val
		case "author":
			vf.Author = val
		case "assignee":
			vf.Assignee = val
		case "sort":
			vf.Sort = val
		case "limit":
			vf.Limit = val
		case "columns":
			vf.Columns = val
		case "op":
			vf.Op = val
		case "field":
			vf.Field = val
		case "group_by":
			vf.GroupBy = val
		case "remove":
			vf.Remove = true
		}
	}
	keys := make([][2]int, 0, len(wheres))
	for k := range wheres {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(a, b int) bool {
		if keys[a][0] != keys[b][0] {
			return keys[a][0] < keys[b][0]
		}
		return keys[a][1] < keys[b][1]
	})
	for _, k := range keys {
		views[k[0]].Where = append(views[k[0]].Where, *wheres[k])
	}
	idx := make([]int, 0, len(views))
	for i := range views {
		idx = append(idx, i)
	}
	sort.Ints(idx)
	out := make([]viewForm, 0, len(idx))
	for _, i := range idx {
		if v := *views[i]; !v.blank() || v.Remove {
			out = append(out, v)
		}
	}
	return out
}

func sumText(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:8])
}

func viewsJSON(views []core.View) string {
	if views == nil {
		views = []core.View{}
	}
	b, _ := json.MarshalIndent(views, "", "  ")
	return string(b)
}

// parseViewsJSON accepts a JSON array of views or an object with "views".
func parseViewsJSON(s string) ([]core.View, error) {
	var views []core.View
	if err := json.Unmarshal([]byte(s), &views); err == nil {
		return views, nil
	}
	var obj struct {
		Views []core.View `json:"views"`
	}
	if err := json.Unmarshal([]byte(s), &obj); err != nil {
		return nil, err
	}
	return obj.Views, nil
}

func authorOptionsFor(members []core.Member, current string) []Option {
	opts := []Option{{"", "Anyone"}, {"me", "Me (whoever views it)"}}
	seen := map[string]bool{"": true, "me": true}
	for _, m := range members {
		opts = append(opts, Option{m.UserID, m.Name})
		seen[m.UserID] = true
	}
	if !seen[current] {
		opts = append(opts, Option{current, current})
	}
	return opts
}

var viewIdxRE = regexp.MustCompile(`^views\[(\d+)\]$`)

// dashForm is everything the dashboard form page renders.
type dashForm struct {
	Form      *Form
	Views     []viewForm
	JSON      string
	JSONSum   string
	Dashboard *core.Dashboard
}

func (a *App) renderDashboardForm(w http.ResponseWriter, r *http.Request, c *core.Collection, status int, df dashForm) {
	ctx, actor := r.Context(), viewer(r).Actor
	types, err := a.svc.ListTypes(ctx, actor, c.ID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	members, err := a.svc.ListMembers(ctx, actor, c.ID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	agents, err := a.svc.ListAgents(ctx, actor, c.ID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	keySet := map[string]bool{}
	var fieldKeys, numeric []string
	for _, t := range types {
		for _, f := range t.Fields {
			if !keySet[f.Key] {
				keySet[f.Key] = true
				fieldKeys = append(fieldKeys, f.Key)
			}
			if f.Kind == core.KindNumber || f.Kind == core.KindMoney {
				numeric = append(numeric, f.Key)
			}
		}
	}
	sort.Strings(fieldKeys)
	// Pad for no-JS use: one blank view, two blank conditions per view.
	views := append([]viewForm{}, df.Views...)
	spare := newViewForm()
	spare.Spare = len(df.Views) > 0
	views = append(views, spare)
	for i := range views {
		views[i].I = i
		views[i].Where = append(append([]whereRow{}, views[i].Where...), whereRow{Op: "eq"}, whereRow{Op: "eq"})
		views[i].AuthorOpts = authorOptionsFor(members, views[i].Author)
		views[i].AssigneeOpts = assigneeOptions(members, agents, "Anyone", "Me (whoever views it)", views[i].Assignee)
	}
	blank := newViewForm()
	blank.AuthorOpts = authorOptionsFor(members, "")
	blank.AssigneeOpts = assigneeOptions(members, agents, "Anyone", "Me (whoever views it)", "")
	title := "New dashboard"
	action := collPath(c, "dashboards", "new")
	if df.Dashboard != nil {
		title = "Edit " + df.Dashboard.Name
		action = collPath(c, "dashboards", df.Dashboard.ID, "edit")
	}
	a.render(w, r, status, "dashboard_form.html", Data{
		"Title": title, "Nav": "dashboards", "Form": df.Form, "Views": views, "Blank": blank, "Action": action,
		"Dashboard": df.Dashboard, "JSON": df.JSON, "JSONSum": df.JSONSum, "TypeList": types,
		"RangeOptions": rangeOptions("Use from / to"), "FieldKeys": fieldKeys, "NumericKeys": numeric,
		"GroupKeys": append([]string{"type", "tag", "author", "day", "week", "month"}, fieldKeys...),
		"WhereOps":  whereOpOptions, "NextView": len(views), "BlankWhere": whereRow{Op: "eq"},
		"KindOptions":  []Option{{core.ViewList, "List"}, {core.ViewTable, "Table"}, {core.ViewMetric, "Metric (one number)"}, {core.ViewBreakdown, "Breakdown (bars)"}},
		"WidthOptions": []Option{{core.WidthFull, "Full width"}, {core.WidthHalf, "Half width"}},
		"SortOptions": []Option{{"", "Default (newest first)"}, {core.SortDateDesc, "Date, newest first"}, {core.SortDateAsc, "Date, oldest first"},
			{core.SortCreatedDesc, "Recently added"}, {core.SortUpdatedDesc, "Recently updated"}, {core.SortRelevance, "Best match (needs a query)"}},
		"OpOptions": []Option{{"", "Count (default)"}, {"count", "Count"}, {"sum", "Sum"}, {"avg", "Average"}, {"min", "Smallest"}, {"max", "Largest"}},
	})
}

func (a *App) dashboardNewPage(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	js := viewsJSON(nil)
	a.renderDashboardForm(w, r, c, http.StatusOK, dashForm{Form: newForm(nil), JSON: js, JSONSum: sumText(js)})
}

func (a *App) dashboardEditPage(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	d, err := a.dashboardIn(r, c)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	vfs := make([]viewForm, 0, len(d.Views))
	for _, v := range d.Views {
		vfs = append(vfs, fromView(v))
	}
	js := viewsJSON(d.Views)
	a.renderDashboardForm(w, r, c, http.StatusOK, dashForm{
		Form:  newForm(map[string]string{"name": d.Name, "description": d.Description}),
		Views: vfs, JSON: js, JSONSum: sumText(js), Dashboard: d,
	})
}

func (a *App) dashboardCreate(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	a.dashboardSave(w, r, c, nil)
}

func (a *App) dashboardUpdate(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	d, err := a.dashboardIn(r, c)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.dashboardSave(w, r, c, d)
}

// dashboardSave handles both create and edit. A changed "advanced" JSON box
// wins over the per-view fields.
func (a *App) dashboardSave(w http.ResponseWriter, r *http.Request, c *core.Collection, existing *core.Dashboard) {
	f := formFrom(r)
	vfs := parseViewForms(r)
	jsonText := strings.TrimSpace(f.Val("views_json"))
	origSum := f.Val("views_json_sum")
	useJSON := jsonText != "" && sumText(jsonText) != origSum

	df := dashForm{Form: f, Dashboard: existing, JSONSum: origSum}
	var views []core.View
	var pos []int
	if useJSON {
		parsed, err := parseViewsJSON(jsonText)
		df.JSON = jsonText
		if err != nil {
			f.Errors["views_json"] = "is not valid JSON: " + err.Error()
			f.Message = "Please fix the problems below."
			df.Views = vfs
			a.renderDashboardForm(w, r, c, http.StatusUnprocessableEntity, df)
			return
		}
		views = parsed
		vfs = vfs[:0]
		for i, v := range views {
			vfs = append(vfs, fromView(v))
			pos = append(pos, i)
		}
	} else {
		local := false
		for i := range vfs {
			if vfs[i].Remove {
				continue
			}
			v, msg := vfs[i].toView()
			if msg != "" {
				vfs[i].Err = msg
				local = true
			}
			views = append(views, v)
			pos = append(pos, i)
		}
		df.JSON = viewsJSON(views)
		df.JSONSum = sumText(df.JSON)
		if local {
			f.Message = "Please fix the problems below."
			df.Views = vfs
			a.renderDashboardForm(w, r, c, http.StatusUnprocessableEntity, df)
			return
		}
	}
	in := core.SaveDashboardInput{Name: f.Val("name"), Description: f.Val("description"), Views: views}
	if existing != nil {
		in.ID = existing.ID
	}
	saved, err := a.svc.SaveDashboard(r.Context(), viewer(r).Actor, c.ID, in)
	if err != nil {
		e, ok := core.AsError(err)
		if !ok {
			a.fail(w, r, err)
			return
		}
		if e.Kind != core.Validation && e.Kind != core.Conflict {
			a.fail(w, r, err)
			return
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
			if m := viewIdxRE.FindStringSubmatch(k); m != nil {
				if n, _ := strconv.Atoi(m[1]); n < len(pos) && pos[n] < len(vfs) {
					vfs[pos[n]].Err = upperFirst(msg)
					continue
				}
			}
			if k == "name" || k == "description" {
				f.Errors[k] = msg
				continue
			}
			extra = append(extra, msg)
		}
		if len(e.Fields) == 0 {
			f.Message = e.Message
		}
		if len(extra) > 0 {
			f.Message += " " + strings.Join(extra, "; ")
		}
		df.Views = vfs
		a.renderDashboardForm(w, r, c, formStatus(err), df)
		return
	}
	a.flash(w, "ok", "Dashboard saved.")
	a.redirect(w, r, collPath(c, "dashboards", saved.ID))
}
