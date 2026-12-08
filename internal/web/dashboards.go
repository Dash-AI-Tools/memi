package web

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/Dash-AI-Tools/memi/internal/core"
)

func (a *App) dashboardRoutes() {
	a.coll("GET /app/c/{slug}/dashboards", core.RoleViewer, a.dashboardsPage)
	a.coll("GET /app/c/{slug}/dashboards/new", core.RoleEditor, a.dashboardNewPage)
	a.coll("POST /app/c/{slug}/dashboards/new", core.RoleEditor, a.dashboardCreate)
	a.coll("GET /app/c/{slug}/dashboards/{id}", core.RoleViewer, a.dashboardView)
	a.coll("GET /app/c/{slug}/dashboards/{id}/edit", core.RoleEditor, a.dashboardEditPage)
	a.coll("POST /app/c/{slug}/dashboards/{id}/edit", core.RoleEditor, a.dashboardUpdate)
	a.coll("POST /app/c/{slug}/dashboards/{id}/delete", core.RoleEditor, a.dashboardDelete)
}

func (a *App) dashboardsPage(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	ds, err := a.svc.ListDashboards(r.Context(), viewer(r).Actor, c.ID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.render(w, r, http.StatusOK, "dashboards.html", Data{
		"Title": "Dashboards", "Nav": "dashboards", "Dashboards": ds, "CanEdit": canEdit(c.Role),
	})
}

// dashboardIn loads a dashboard and checks it belongs to the collection.
func (a *App) dashboardIn(r *http.Request, c *core.Collection) (*core.Dashboard, error) {
	d, err := a.svc.GetDashboard(r.Context(), viewer(r).Actor, r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	if d.CollectionID != c.ID {
		return nil, core.NewError(core.NotFound, "dashboard not found")
	}
	return d, nil
}

// --- computed view -----------------------------------------------------------

type bar struct{ Label, Value, Width string }

type viewOut struct {
	Title, Kind, Class, Hue, Example, Error string
	AddHref                                 string
	Total                                   int
	Rows                                    []entryRow
	Headers                                 []string
	Table                                   [][]fieldVal
	Metric, Sub                             string
	Bars                                    []bar
}

// formatValue renders an aggregate value: money with its currency, counts as
// whole numbers, anything else with up to two decimals.
func formatValue(op string, v float64, currency string) string {
	switch {
	case currency != "":
		return formatMoney(v, currency)
	case op == core.OpCount || op == "":
		return formatNumber(v, 0)
	}
	return formatNumber(v, 2)
}

func columnLabel(key string, types []core.EntryType) string {
	for _, t := range types {
		if f, ok := fieldByKey(&t, key); ok && f.Label != "" {
			return f.Label
		}
	}
	return humanKey(key)
}

func (a *App) buildViewOut(c *core.Collection, vr core.ViewResult, types []core.EntryType, idx map[string]*core.EntryType) viewOut {
	out := viewOut{Title: vr.Title, Kind: vr.Kind, Error: vr.Error, Total: vr.Total, Class: "w-full"}
	if vr.Width == core.WidthHalf {
		out.Class = "w-half"
	}
	if vr.Error != "" {
		return out
	}
	loc := c.Location()
	switch vr.Kind {
	case core.ViewList:
		out.Rows = buildRows(c, vr.Entries, idx)
	case core.ViewTable:
		for _, col := range vr.Columns {
			out.Headers = append(out.Headers, columnLabel(col, types))
		}
		for _, e := range vr.Entries {
			t := idx[e.Type]
			row := make([]fieldVal, 0, len(vr.Columns))
			for _, col := range vr.Columns {
				fv := fieldVal{Key: col}
				switch col {
				case "title":
					fv.Text, fv.Href = entryTitle(e), collPath(c, "entries", e.ID)
				case "type":
					fv.Text = strings.TrimSpace(e.TypeIcon + " " + e.TypeName)
				case "date":
					fv.Text = formatAt(e, t, loc)
				case "author":
					fv.Text = e.AuthorName
				case "tags":
					fv.Items = e.Tags
				default:
					if d, ok := fieldByKey(t, col); ok {
						if v, ok := formatField(d, e, c); ok {
							fv = v
						}
					}
				}
				row = append(row, fv)
			}
			out.Table = append(out.Table, row)
		}
	case core.ViewMetric:
		switch {
		case vr.Count == 0 && vr.Op != core.OpCount && vr.Op != core.OpSum:
			out.Metric = "-"
		default:
			out.Metric = formatValue(vr.Op, vr.Value, vr.Currency)
		}
	case core.ViewBreakdown:
		max := 0.0
		for _, g := range vr.Groups {
			if g.Value > max {
				max = g.Value
			}
		}
		for _, g := range vr.Groups {
			pct := 0.0
			if max > 0 && g.Value > 0 {
				pct = g.Value / max * 100
			}
			out.Bars = append(out.Bars, bar{Label: g.Label, Value: formatValue(vr.Op, g.Value, vr.Currency),
				Width: formatNumber(pct, 1) + "%"})
		}
	}
	return out
}

// metricSub says in plain words what a metric adds up, e.g. "Total of 3 expenses".
func metricSub(vr core.ViewResult, types []string, idx map[string]*core.EntryType) string {
	if vr.Op == core.OpCount || vr.Op == "" {
		return ""
	}
	noun := "entry"
	if len(types) == 1 {
		if t := idx[types[0]]; t != nil && t.Name != "" {
			noun = strings.ToLower(t.Name)
		}
	}
	if vr.Count == 0 {
		return "No " + nounPlural(noun) + " yet"
	}
	n := formatNumber(float64(vr.Count), 0) + " "
	if vr.Count == 1 {
		n += noun
	} else {
		n += nounPlural(noun)
	}
	switch vr.Op {
	case core.OpAvg:
		return "Average of " + n
	case core.OpMin:
		return "Lowest of " + n
	case core.OpMax:
		return "Highest of " + n
	}
	return "Total of " + n
}

// nounPlural makes an English plural of a lower-case noun: entry→entries, expense→expenses.
func nounPlural(s string) string {
	switch {
	case strings.HasSuffix(s, "y") && len(s) > 1 && !strings.ContainsAny(s[len(s)-2:len(s)-1], "aeiou"):
		return s[:len(s)-1] + "ies"
	case strings.HasSuffix(s, "s"), strings.HasSuffix(s, "x"), strings.HasSuffix(s, "ch"), strings.HasSuffix(s, "sh"):
		return s + "es"
	}
	return s + "s"
}

func (a *App) dashboardView(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	ctx, actor := r.Context(), viewer(r).Actor
	d, err := a.dashboardIn(r, c)
	if err != nil {
		a.fail(w, r, err)
		return
	}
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
	q := r.URL.Query()
	get := func(k string) string { return strings.TrimSpace(q.Get(k)) }
	f := newForm(map[string]string{"range": get("range"), "from": get("from"), "to": get("to"),
		"author": get("author"), "tags": get("tags"), "q": get("q")})
	ov := core.Overrides{Range: f.Val("range"), From: f.Val("from"), To: f.Val("to"), Author: f.Val("author"),
		Tags: splitList(f.Val("tags")), Query: f.Val("q")}
	data := Data{
		"Title": d.Name, "Nav": "dashboards", "Dashboard": d, "Form": f, "CanEdit": canEdit(c.Role),
		"RangeOptions": rangeOptions("Each view's own range"), "AuthorOptions": memberOptions(members, "Anyone"),
		"Filtered": ov.Range != "" || ov.From != "" || ov.To != "" || ov.Author != "" || len(ov.Tags) > 0 || ov.Query != "",
	}
	res, err := a.svc.ComputeDashboard(ctx, actor, d.ID, ov)
	if err != nil {
		if !f.Apply(err) {
			a.fail(w, r, err)
			return
		}
		a.render(w, r, http.StatusOK, "dashboard.html", data)
		return
	}
	idx := typeIndex(types)
	views := make([]viewOut, 0, len(res.Views))
	for i, vr := range res.Views {
		vo := a.buildViewOut(c, vr, types, idx)
		if i < len(res.Dashboard.Views) {
			vo.Hue = viewHue(res.Dashboard.Views[i].Filter.Types)
			vo.Example = viewExample(res.Dashboard.Views[i].Filter.Types)
			if vr.Kind == core.ViewMetric && vr.Error == "" {
				vo.Sub = metricSub(vr, res.Dashboard.Views[i].Filter.Types, idx)
			}
			if canEdit(c.Role) {
				vo.AddHref = collPath(c, "entries", "new")
				if ts := res.Dashboard.Views[i].Filter.Types; len(ts) == 1 {
					vo.AddHref += "?type=" + url.QueryEscape(ts[0])
				}
			}
		}
		views = append(views, vo)
	}
	data["Views"] = views
	a.render(w, r, http.StatusOK, "dashboard.html", data)
}

func (a *App) dashboardDelete(w http.ResponseWriter, r *http.Request, c *core.Collection) {
	d, err := a.dashboardIn(r, c)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if err := a.svc.DeleteDashboard(r.Context(), viewer(r).Actor, d.ID); err != nil {
		a.fail(w, r, err)
		return
	}
	a.flash(w, "ok", "Dashboard deleted.")
	a.redirect(w, r, collPath(c, "dashboards"))
}
