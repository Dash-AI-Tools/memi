package mcpserver

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Dash-AI-Tools/memi/internal/core"
)

func registerTools(s *mcp.Server, svc *core.Service) {
	registerReadTools(s, svc)
	registerWriteTools(s, svc)
}

type whoamiOut struct {
	Name              string          `json:"name" jsonschema:"your user's display name"`
	Email             string          `json:"email" jsonschema:"your user's email"`
	TokenName         string          `json:"token_name" jsonschema:"name of the API token you are using"`
	Scope             string          `json:"scope" jsonschema:"read (no writes) or write"`
	DefaultCollection string          `json:"default_collection" jsonschema:"slug of the collection used when collection is omitted"`
	Collections       []collectionOut `json:"collections" jsonschema:"collections you can use, with your role in each"`
}

type collectionsOut struct {
	Collections []collectionOut `json:"collections" jsonschema:"collections you belong to"`
}

type typesOut struct {
	Collection string    `json:"collection" jsonschema:"slug of the collection"`
	Currency   string    `json:"currency" jsonschema:"currency of money amounts in this collection"`
	Types      []typeOut `json:"types" jsonschema:"entry types with their fields"`
}

type searchOut struct {
	Total   int        `json:"total" jsonschema:"number of entries matching, ignoring paging"`
	Count   int        `json:"count" jsonschema:"number of entries returned in this page"`
	Offset  int        `json:"offset" jsonschema:"offset of this page"`
	Entries []entryOut `json:"entries" jsonschema:"matching entries (body truncated to 500 characters)"`
}

type aggregateOut struct {
	Collection string     `json:"collection" jsonschema:"slug of the collection"`
	Op         string     `json:"op" jsonschema:"operation computed"`
	Field      string     `json:"field,omitempty" jsonschema:"field aggregated"`
	GroupBy    string     `json:"group_by,omitempty" jsonschema:"grouping used"`
	Total      float64    `json:"total" jsonschema:"value over all matching entries"`
	Count      int        `json:"count" jsonschema:"number of entries that contributed"`
	Currency   string     `json:"currency,omitempty" jsonschema:"currency of the values when field is a money field"`
	Groups     []groupOut `json:"groups" jsonschema:"one row per group when group_by is set"`
}

type dashboardsOut struct {
	Collection string          `json:"collection" jsonschema:"slug of the collection"`
	Dashboards []dashboardInfo `json:"dashboards" jsonschema:"dashboards of the collection"`
}

type dashboardInfo struct {
	ID          string   `json:"id" jsonschema:"dashboard id for get_dashboard"`
	Name        string   `json:"name" jsonschema:"dashboard name"`
	Description string   `json:"description,omitempty" jsonschema:"what it shows"`
	Views       []string `json:"views" jsonschema:"titles of its panels"`
}

type viewResultOut struct {
	Title    string     `json:"title" jsonschema:"panel title"`
	Kind     string     `json:"kind" jsonschema:"list, table, metric or breakdown"`
	Total    int        `json:"total" jsonschema:"list/table: number of matching entries"`
	Entries  []entryOut `json:"entries,omitempty" jsonschema:"list/table: rows"`
	Columns  []string   `json:"columns,omitempty" jsonschema:"table: columns to show"`
	Op       string     `json:"op,omitempty" jsonschema:"metric/breakdown: operation"`
	Field    string     `json:"field,omitempty" jsonschema:"metric/breakdown: field"`
	Value    float64    `json:"value" jsonschema:"metric: the computed value; breakdown: the total"`
	Count    int        `json:"count" jsonschema:"metric/breakdown: entries that contributed"`
	Groups   []groupOut `json:"groups,omitempty" jsonschema:"breakdown: value per group"`
	Currency string     `json:"currency,omitempty" jsonschema:"currency when the field is money"`
	Error    string     `json:"error,omitempty" jsonschema:"set when this panel could not be computed"`
}

type dashboardResultOut struct {
	ID          string          `json:"id" jsonschema:"dashboard id"`
	Name        string          `json:"name" jsonschema:"dashboard name"`
	Description string          `json:"description,omitempty" jsonschema:"what it shows"`
	Views       []viewResultOut `json:"views" jsonschema:"each panel with its computed result"`
}

func registerReadTools(s *mcp.Server, svc *core.Service) {
	addTool(s, "whoami", "Who am I",
		"Returns who you act for (name, email), the API token name and scope (read or write), your default collection and every collection you can use with your role. Call this first, before writing.",
		true, func(ctx context.Context, a core.Actor, _ emptyIn) (whoamiOut, string, error) {
			u, err := svc.GetUser(ctx, a.UserID)
			if err != nil {
				return whoamiOut{}, "", err
			}
			def, err := svc.ResolveCollection(ctx, a, "")
			if err != nil {
				return whoamiOut{}, "", err
			}
			cols, err := svc.ListCollections(ctx, a)
			if err != nil {
				return whoamiOut{}, "", err
			}
			out := whoamiOut{Name: u.Name, Email: u.Email, TokenName: a.TokenName, Scope: string(a.Scope),
				DefaultCollection: def.Slug, Collections: make([]collectionOut, len(cols))}
			var b strings.Builder
			fmt.Fprintf(&b, "You are acting for %s <%s> with token %q (scope: %s).\nDefault collection: %s\nCollections:", u.Name, u.Email, a.TokenName, a.Scope, def.Slug)
			for i, c := range cols {
				out.Collections[i] = collectionView(c)
				fmt.Fprintf(&b, "\n- %s \"%s\" (role: %s, currency: %s, timezone: %s)", c.Slug, c.Name, c.Role, c.Currency, c.Timezone)
			}
			return out, b.String(), nil
		})

	addTool(s, "list_collections", "List collections",
		"Lists the collections you belong to with your role, member names, agents (members' API tokens, which entries can be assigned to), timezone and currency.",
		true, func(ctx context.Context, a core.Actor, _ emptyIn) (collectionsOut, string, error) {
			cols, err := svc.ListCollections(ctx, a)
			if err != nil {
				return collectionsOut{}, "", err
			}
			out := collectionsOut{Collections: make([]collectionOut, len(cols))}
			var b strings.Builder
			for i, c := range cols {
				ms, err := svc.ListMembers(ctx, a, c.ID)
				if err != nil {
					return collectionsOut{}, "", err
				}
				co := collectionView(c)
				names := make([]string, len(ms))
				for j, m := range ms {
					co.Members = append(co.Members, memberOut{Name: m.Name, Role: string(m.Role)})
					names[j] = m.Name + " (" + string(m.Role) + ")"
				}
				agents, err := svc.ListAgents(ctx, a, c.ID)
				if err != nil {
					return collectionsOut{}, "", err
				}
				agentNames := make([]string, len(agents))
				for j, ag := range agents {
					co.Agents = append(co.Agents, agentOut{Name: ag.Name, Owner: ag.OwnerName, Ref: "agent:" + ag.ID})
					agentNames[j] = ag.Name + " (" + ag.OwnerName + ")"
				}
				out.Collections[i] = co
				if i > 0 {
					b.WriteString("\n")
				}
				fmt.Fprintf(&b, "%s \"%s\" - your role: %s; currency %s; timezone %s; members: %s", c.Slug, c.Name, c.Role, c.Currency, c.Timezone, strings.Join(names, ", "))
				if len(agents) > 0 {
					fmt.Fprintf(&b, "; agents: %s", strings.Join(agentNames, ", "))
				}
			}
			return out, b.String(), nil
		})

	addTool(s, "list_types", "List entry types",
		"Lists the entry types of a collection with their key, name, description, date field and field definitions (key, label, kind, required, options). Call before remember to pick the most specific type and learn which data keys it takes.",
		true, func(ctx context.Context, a core.Actor, in collectionArg) (typesOut, string, error) {
			col, err := svc.ResolveCollection(ctx, a, in.Collection)
			if err != nil {
				return typesOut{}, "", err
			}
			ts, err := svc.ListTypes(ctx, a, col.ID)
			if err != nil {
				return typesOut{}, "", err
			}
			out := typesOut{Collection: col.Slug, Currency: col.Currency, Types: make([]typeOut, len(ts))}
			var b strings.Builder
			fmt.Fprintf(&b, "Entry types in %s (money in %s):", col.Slug, col.Currency)
			for i, t := range ts {
				out.Types[i] = typeView(t)
				b.WriteString("\n" + typeText(out.Types[i]))
			}
			return out, b.String(), nil
		})

	addTool(s, "search", "Search entries",
		"Searches entries with optional full-text query and filters (types, tags, author, date range, conditions on type fields) and returns them with body excerpts (up to 500 characters), data, tags, date, author, token name and attachment count, plus the total match count. Use get_entry for the full body and attachments.",
		true, func(ctx context.Context, a core.Actor, in searchIn) (searchOut, string, error) {
			f := in.filterIn.toCore()
			f.Collection, f.Sort, f.Limit, f.Offset = in.Collection, in.Sort, in.Limit, in.Offset
			res, err := svc.Search(ctx, a, f)
			if err != nil {
				return searchOut{}, "", err
			}
			out := searchOut{Total: res.Total, Count: len(res.Entries), Offset: in.Offset, Entries: entryViews(res.Entries, false)}
			var b strings.Builder
			fmt.Fprintf(&b, "%d of %d matching entries", out.Count, out.Total)
			for _, e := range out.Entries {
				b.WriteString("\n" + entryLine(e))
			}
			return out, b.String(), nil
		})

	addTool(s, "get_entry", "Get an entry",
		"Returns one entry with its full body, data, tags, attribution, assignees, notes (annotations, oldest first) and attachment metadata including download URLs (fetch them with the same Authorization: Bearer header).",
		true, func(ctx context.Context, a core.Actor, in idIn) (entryOut, string, error) {
			e, err := svc.GetEntry(ctx, a, in.ID)
			if err != nil {
				return entryOut{}, "", err
			}
			out := entryView(*e, true)
			atts, err := svc.ListAttachments(ctx, a, e.ID)
			if err != nil {
				return entryOut{}, "", err
			}
			for _, at := range atts {
				out.Attachments = append(out.Attachments, attachmentView(at))
			}
			notes, err := svc.ListAnnotations(ctx, a, e.ID)
			if err != nil {
				return entryOut{}, "", err
			}
			for _, n := range notes {
				out.Annotations = append(out.Annotations, annotationView(n))
			}
			return out, entryDetail(out), nil
		})

	addTool(s, "aggregate", "Aggregate entries",
		"Computes count, sum, avg, min or max over the entries matching the filter, optionally grouped (for example sum of amount per category this month). Amounts are in the collection currency.",
		true, func(ctx context.Context, a core.Actor, in aggregateIn) (aggregateOut, string, error) {
			req := core.AggregateRequest{Filter: in.filterIn.toCore(), Op: in.Op, Field: in.Field, GroupBy: in.GroupBy}
			req.Collection = in.Collection
			col, err := svc.ResolveCollection(ctx, a, in.Collection)
			if err != nil {
				return aggregateOut{}, "", err
			}
			req.Collection = col.ID
			res, err := svc.Aggregate(ctx, a, req)
			if err != nil {
				return aggregateOut{}, "", err
			}
			out := aggregateOut{Collection: col.Slug, Op: res.Op, Field: res.Field, GroupBy: res.GroupBy, Total: res.Total,
				Count: res.Count, Currency: res.Currency, Groups: groupViews(res.Groups)}
			return out, aggregateText(out), nil
		})

	addTool(s, "list_dashboards", "List dashboards",
		"Lists the dashboards of a collection (id, name, description, panel titles). Use get_dashboard for computed results.",
		true, func(ctx context.Context, a core.Actor, in collectionArg) (dashboardsOut, string, error) {
			col, err := svc.ResolveCollection(ctx, a, in.Collection)
			if err != nil {
				return dashboardsOut{}, "", err
			}
			ds, err := svc.ListDashboards(ctx, a, col.ID)
			if err != nil {
				return dashboardsOut{}, "", err
			}
			out := dashboardsOut{Collection: col.Slug, Dashboards: make([]dashboardInfo, len(ds))}
			var b strings.Builder
			fmt.Fprintf(&b, "%d dashboard(s) in %s", len(ds), col.Slug)
			for i, d := range ds {
				titles := make([]string, len(d.Views))
				for j, v := range d.Views {
					titles[j] = v.Title
				}
				out.Dashboards[i] = dashboardInfo{ID: d.ID, Name: d.Name, Description: d.Description, Views: titles}
				fmt.Fprintf(&b, "\n- %s (%s): %s", d.Name, d.ID, strings.Join(titles, "; "))
			}
			return out, b.String(), nil
		})

	addTool(s, "get_dashboard", "Get a dashboard",
		"Returns a dashboard with each panel's computed result (entries, metric value or per-group breakdown). Optional overrides (range, from, to, author, tags, query) apply on top of every panel.",
		true, func(ctx context.Context, a core.Actor, in getDashboardIn) (dashboardResultOut, string, error) {
			res, err := svc.ComputeDashboard(ctx, a, in.ID, core.Overrides{Range: in.Range, From: in.From, To: in.To,
				Author: in.Author, Tags: in.Tags, Query: in.Query})
			if err != nil {
				return dashboardResultOut{}, "", err
			}
			out := dashboardResultOut{ID: res.Dashboard.ID, Name: res.Dashboard.Name, Description: res.Dashboard.Description,
				Views: make([]viewResultOut, len(res.Views))}
			var b strings.Builder
			fmt.Fprintf(&b, "Dashboard %s", res.Dashboard.Name)
			for i, v := range res.Views {
				out.Views[i] = viewResultOut{Title: v.Title, Kind: v.Kind, Total: v.Total, Entries: entryViews(v.Entries, false),
					Columns: v.Columns, Op: v.Op, Field: v.Field, Value: v.Value, Count: v.Count, Groups: groupViews(v.Groups),
					Currency: v.Currency, Error: v.Error}
				if len(v.Entries) == 0 {
					out.Views[i].Entries = nil
				}
				if len(v.Groups) == 0 {
					out.Views[i].Groups = nil
				}
				b.WriteString("\n\n" + viewText(out.Views[i]))
			}
			return out, b.String(), nil
		})
}

func aggregateText(o aggregateOut) string {
	cur := ""
	if o.Currency != "" {
		cur = " " + o.Currency
	}
	what := o.Op
	if o.Field != "" {
		what += " of " + o.Field
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s%s over %d entries", what, num(o.Total), cur, o.Count)
	if o.GroupBy != "" {
		fmt.Fprintf(&b, ", by %s:", o.GroupBy)
		for _, g := range o.Groups {
			fmt.Fprintf(&b, "\n- %s: %s%s (%d)", g.Label, num(g.Value), cur, g.Count)
		}
	}
	return b.String()
}

func viewText(v viewResultOut) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## %s (%s)", v.Title, v.Kind)
	switch {
	case v.Error != "":
		b.WriteString("\nerror: " + v.Error)
	case v.Kind == core.ViewMetric:
		fmt.Fprintf(&b, "\n%s%s = %s%s", v.Op, ofField(v.Field), num(v.Value), curSuffix(v.Currency))
	case v.Kind == core.ViewBreakdown:
		fmt.Fprintf(&b, "\n%s%s total %s%s", v.Op, ofField(v.Field), num(v.Value), curSuffix(v.Currency))
		for _, g := range v.Groups {
			fmt.Fprintf(&b, "\n- %s: %s (%d)", g.Label, num(g.Value), g.Count)
		}
	default:
		fmt.Fprintf(&b, "\n%d matching", v.Total)
		for _, e := range v.Entries {
			b.WriteString("\n" + entryLine(e))
		}
	}
	return b.String()
}

func ofField(f string) string {
	if f == "" {
		return ""
	}
	return " of " + f
}

func curSuffix(c string) string {
	if c == "" {
		return ""
	}
	return " " + c
}
