package web

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/Dash-AI-Tools/memi/internal/core"
)

const feedPageSize = 30

func (a *App) feedRoutes() {
	a.user("GET /app", a.appHome)
	a.coll("GET /app/c/{slug}", core.RoleViewer, a.collectionHome)
}

// appHome sends the user to their personal collection.
func (a *App) appHome(w http.ResponseWriter, r *http.Request) {
	c, err := a.svc.ResolveCollection(r.Context(), viewer(r).Actor, "")
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.redirect(w, r, collPath(c))
}

// entryRow is one entry in the feed (and in list/table dashboard views).
type entryRow struct {
	ID          string
	Href        string
	Icon        string
	Hue         string
	TypeName    string
	Title       string
	Date        string
	By          string
	Fields      []fieldVal
	Tags        []string
	Attachments int
	Notes       int
	Assignees   string // "Luis, Claude on laptop"
}

// buildRows turns entries into display rows, showing up to three key fields.
func buildRows(c *core.Collection, entries []core.Entry, types map[string]*core.EntryType) []entryRow {
	loc := c.Location()
	rows := make([]entryRow, 0, len(entries))
	for _, e := range entries {
		t := types[e.Type]
		row := entryRow{
			ID: e.ID, Href: collPath(c, "entries", e.ID), Icon: e.TypeIcon, Hue: typeHue(e.Type), TypeName: e.TypeName,
			Title: entryTitle(e), Date: formatAt(e, t, loc), By: attribution(e), Tags: e.Tags,
			Attachments: e.AttachmentCount, Notes: e.AnnotationCount, Assignees: assigneeNames(e.Assignees),
		}
		if t != nil {
			for _, f := range t.Fields {
				if f.Key == t.DateField || len(row.Fields) >= 3 {
					continue
				}
				if fv, ok := formatField(f, e, c); ok {
					row.Fields = append(row.Fields, fv)
				}
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func memberOptions(members []core.Member, anyLabel string) []Option {
	opts := []Option{{"", anyLabel}}
	for _, m := range members {
		opts = append(opts, Option{m.UserID, m.Name})
	}
	return opts
}

// assigneeNames joins assignee names for compact display.
func assigneeNames(as []core.Assignee) string {
	names := make([]string, len(as))
	for i, a := range as {
		names[i] = a.Name
	}
	return strings.Join(names, ", ")
}

// agentLabel names an agent with its owner: "Claude on laptop (Ana's agent)".
func agentLabel(name, owner string) string {
	return name + " (" + owner + "'s agent)"
}

// assigneeOptions are the choices of an assignee filter: me, nobody, each
// member and each agent. An unknown current value is kept so it stays visible.
func assigneeOptions(members []core.Member, agents []core.Agent, anyLabel, meLabel, current string) []Option {
	opts := []Option{{"", anyLabel}, {"me", meLabel}, {"nobody", "Nobody (unassigned)"}}
	seen := map[string]bool{"": true, "me": true, "nobody": true}
	for _, m := range members {
		opts = append(opts, Option{m.UserID, m.Name})
		seen[m.UserID] = true
	}
	for _, a := range agents {
		v := "agent:" + a.ID
		opts = append(opts, Option{v, agentLabel(a.Name, a.OwnerName)})
		seen[v] = true
	}
	if !seen[current] {
		opts = append(opts, Option{current, current})
	}
	return opts
}

func rangeOptions(anyLabel string) []Option {
	opts := []Option{{"", anyLabel}}
	for _, r := range core.RelativeRanges {
		opts = append(opts, Option{r, humanKey(r)})
	}
	return opts
}

// collectionHome is the entries feed with its filter bar.
func (a *App) collectionHome(w http.ResponseWriter, r *http.Request, c *core.Collection) {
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
	q := r.URL.Query()
	get := func(k string) string { return strings.TrimSpace(q.Get(k)) }
	page, _ := strconv.Atoi(get("page"))
	if page < 1 {
		page = 1
	}
	f := newForm(map[string]string{
		"q": get("q"), "type": get("type"), "tag": get("tag"), "author": get("author"), "assignee": get("assignee"),
		"range": get("range"), "from": get("from"), "to": get("to"),
	})
	filter := core.Filter{
		Collection: c.ID, Query: f.Val("q"), Author: f.Val("author"), Assignee: f.Val("assignee"), Range: f.Val("range"),
		From: f.Val("from"), To: f.Val("to"), Limit: feedPageSize, Offset: (page - 1) * feedPageSize,
	}
	if t := f.Val("type"); t != "" {
		filter.Types = []string{t}
	}
	if t := f.Val("tag"); t != "" {
		filter.Tags = splitList(t)
	}
	if filter.Query != "" {
		filter.Sort = core.SortRelevance
	}
	d := Data{
		"Title": c.Name, "Nav": "feed", "Form": f, "Types": types, "Members": members,
		"TypeOptions": typeOptions(types, "All types"), "AuthorOptions": memberOptions(members, "Anyone"),
		"RangeOptions":    rangeOptions("Any time"),
		"AssigneeOptions": assigneeOptions(members, agents, "Anyone", "Me", f.Val("assignee")),
		"Filtered": f.Val("q") != "" || f.Val("type") != "" || f.Val("tag") != "" || f.Val("author") != "" ||
			f.Val("assignee") != "" || f.Val("range") != "" || f.Val("from") != "" || f.Val("to") != "",
	}
	if dashes, err := a.svc.ListDashboards(ctx, actor, c.ID); err == nil {
		for _, db := range dashes {
			if db.Name == core.OverviewDashboardName {
				d["Overview"] = db.ID
			}
		}
	}
	res, err := a.svc.Search(ctx, actor, filter)
	if err != nil {
		if !f.Apply(err) {
			a.fail(w, r, err)
			return
		}
		a.render(w, r, http.StatusOK, "feed.html", d)
		return
	}
	d["Rows"] = buildRows(c, res.Entries, typeIndex(types))
	d["Total"] = res.Total
	if res.Total > 0 {
		d["From"] = filter.Offset + 1
		d["To"] = filter.Offset + len(res.Entries)
	}
	pageURL := func(p int) string {
		v := url.Values{}
		for k, val := range q {
			if k != "page" && len(val) > 0 && val[0] != "" {
				v[k] = val
			}
		}
		if p > 1 {
			v.Set("page", strconv.Itoa(p))
		}
		s := collPath(c)
		if enc := v.Encode(); enc != "" {
			s += "?" + enc
		}
		return s
	}
	if page > 1 {
		d["Prev"] = pageURL(page - 1)
	}
	if filter.Offset+len(res.Entries) < res.Total {
		d["Next"] = pageURL(page + 1)
	}
	a.render(w, r, http.StatusOK, "feed.html", d)
}

func typeOptions(types []core.EntryType, anyLabel string) []Option {
	opts := []Option{}
	if anyLabel != "" {
		opts = append(opts, Option{"", anyLabel})
	}
	for _, t := range types {
		opts = append(opts, Option{t.Key, strings.TrimSpace(t.Icon + " " + t.Name)})
	}
	return opts
}

// splitList splits a comma-separated list, trimming blanks.
func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
