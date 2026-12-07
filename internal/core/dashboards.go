package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const (
	maxViews         = 24
	maxTableColumns  = 12
	defaultListLimit = 10
	defaultRowLimit  = 20
)

// Built-in table columns; any other column must be a field key.
var builtinColumns = []string{"title", "type", "date", "author", "tags"}

// SaveDashboardInput creates a dashboard (empty ID) or replaces the
// dashboard with that ID, including all of its views.
type SaveDashboardInput struct {
	ID          string `json:"id,omitempty"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Views       []View `json:"views"`
}

// Overrides are dashboard-wide filters applied on top of every view. A range
// (Range, From or To) replaces the date range of each view; Author replaces
// the view's author; Tags are added to the view's tags; Query must match in
// addition to the view's own query.
type Overrides struct {
	Range  string   `json:"range,omitempty"`
	From   string   `json:"from,omitempty"`
	To     string   `json:"to,omitempty"`
	Author string   `json:"author,omitempty"`
	Tags   []string `json:"tags,omitempty"`
	Query  string   `json:"query,omitempty"`
}

// ViewResult is the computed content of one view. List and table views fill
// Entries (and Total, the number of matches); metric views fill Value (and
// Count); breakdown views fill Groups. A view that failed has only Error set.
type ViewResult struct {
	Title    string           `json:"title"`
	Kind     string           `json:"kind"`
	Width    string           `json:"width"`
	Columns  []string         `json:"columns,omitempty"`
	Entries  []Entry          `json:"entries,omitempty"`
	Total    int              `json:"total"`
	Op       string           `json:"op,omitempty"`
	Field    string           `json:"field,omitempty"`
	Value    float64          `json:"value"`
	Count    int              `json:"count"`
	Groups   []AggregateGroup `json:"groups,omitempty"`
	Currency string           `json:"currency,omitempty"`
	Error    string           `json:"error,omitempty"`
}

// DashboardResult is a dashboard with each view computed.
type DashboardResult struct {
	Dashboard Dashboard    `json:"dashboard"`
	Overrides Overrides    `json:"overrides"`
	Views     []ViewResult `json:"views"`
}

const dashboardCols = `id, collection_id, name, description, views, position, coalesce(created_by::text, ''), created_at, updated_at`

func scanDashboard(row pgx.Row) (*Dashboard, error) {
	d := &Dashboard{}
	var raw []byte
	if err := row.Scan(&d.ID, &d.CollectionID, &d.Name, &d.Description, &raw, &d.Position, &d.CreatedBy, &d.CreatedAt, &d.UpdatedAt); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &d.Views); err != nil {
		return nil, fmt.Errorf("decode views of dashboard %s: %w", d.ID, err)
	}
	if d.Views == nil {
		d.Views = []View{}
	}
	return d, nil
}

// ListDashboards returns the collection's dashboards in display order (any member).
func (s *Service) ListDashboards(ctx context.Context, actor Actor, collectionID string) ([]Dashboard, error) {
	if _, err := s.Authorize(ctx, actor, collectionID, RoleViewer); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT `+dashboardCols+` FROM dashboards WHERE collection_id = $1 ORDER BY position, lower(name), id`, collectionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Dashboard{}
	for rows.Next() {
		d, err := scanDashboard(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

// GetDashboard returns one dashboard definition by id (any member of its collection).
func (s *Service) GetDashboard(ctx context.Context, actor Actor, id string) (*Dashboard, error) {
	d, err := s.loadDashboard(ctx, id)
	if err != nil {
		return nil, err
	}
	if _, err := s.Authorize(ctx, actor, d.CollectionID, RoleViewer); err != nil {
		if IsKind(err, NotFound) {
			return nil, NewError(NotFound, "dashboard not found")
		}
		return nil, err
	}
	return d, nil
}

func (s *Service) loadDashboard(ctx context.Context, id string) (*Dashboard, error) {
	notFound := NewError(NotFound, "dashboard not found")
	if !ValidUUID(id) {
		return nil, notFound
	}
	d, err := scanDashboard(s.pool.QueryRow(ctx, `SELECT `+dashboardCols+` FROM dashboards WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound
	}
	return d, err
}

// SaveDashboard validates the views against the collection's types and stores
// the dashboard: created when in.ID is empty, otherwise replaced (editor role).
func (s *Service) SaveDashboard(ctx context.Context, actor Actor, collectionID string, in SaveDashboardInput) (*Dashboard, error) {
	col, err := s.Authorize(ctx, actor, collectionID, RoleEditor)
	if err != nil {
		return nil, err
	}
	fe := map[string]string{}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		fe["name"] = "is required"
	} else if utf8.RuneCountInString(name) > 100 {
		fe["name"] = "must be at most 100 characters"
	}
	desc := strings.TrimSpace(in.Description)
	if utf8.RuneCountInString(desc) > 1000 {
		fe["description"] = "must be at most 1000 characters"
	}
	if len(fe) > 0 {
		return nil, NewValidation("invalid dashboard", fe)
	}
	ev, err := s.newEnv(ctx, actor, col)
	if err != nil {
		return nil, err
	}
	views, err := ev.validateViews(ctx, in.Views)
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(views)
	var id string
	if in.ID == "" {
		err = s.pool.QueryRow(ctx, `
			INSERT INTO dashboards (collection_id, name, description, views, position, created_by)
			VALUES ($1, $2, $3, $4, (SELECT coalesce(max(position) + 1, 0) FROM dashboards WHERE collection_id = $1), $5)
			RETURNING id`, col.ID, name, desc, raw, actor.UserID).Scan(&id)
	} else {
		if !ValidUUID(in.ID) {
			return nil, NewError(NotFound, "dashboard not found")
		}
		err = s.pool.QueryRow(ctx, `
			UPDATE dashboards SET name = $3, description = $4, views = $5, updated_at = now()
			WHERE id = $1 AND collection_id = $2 RETURNING id`, in.ID, col.ID, name, desc, raw).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, NewError(NotFound, "dashboard not found in this collection")
		}
	}
	if err != nil {
		return nil, err
	}
	return s.loadDashboard(ctx, id)
}

// DeleteDashboard removes a dashboard (editor role).
func (s *Service) DeleteDashboard(ctx context.Context, actor Actor, id string) error {
	if err := actor.requireWrite(); err != nil {
		return err
	}
	d, err := s.loadDashboard(ctx, id)
	if err != nil {
		return err
	}
	if _, err := s.Authorize(ctx, actor, d.CollectionID, RoleEditor); err != nil {
		if IsKind(err, NotFound) {
			return NewError(NotFound, "dashboard not found")
		}
		return err
	}
	_, err = s.pool.Exec(ctx, `DELETE FROM dashboards WHERE id = $1`, id)
	return err
}

func (ev *env) validateViews(ctx context.Context, in []View) ([]View, error) {
	if len(in) > maxViews {
		return nil, NewValidation(fmt.Sprintf("a dashboard can have at most %d views (got %d)", maxViews, len(in)),
			map[string]string{"views": fmt.Sprintf("at most %d views", maxViews)})
	}
	out := make([]View, 0, len(in))
	fe := map[string]string{}
	var first string
	for i, v := range in {
		nv, err := ev.validateView(ctx, v)
		if err != nil {
			e, ok := AsError(err)
			if !ok {
				return nil, err
			}
			msg := e.Message
			label := fmt.Sprintf("views[%d]", i)
			if t := strings.TrimSpace(v.Title); t != "" {
				msg = fmt.Sprintf("view %q: %s", t, msg)
			}
			fe[label] = msg
			if first == "" {
				first = label + ": " + msg
			}
			continue
		}
		out = append(out, nv)
	}
	if len(fe) > 0 {
		return nil, NewValidation("invalid dashboard: "+first, fe)
	}
	return out, nil
}

func (ev *env) validateView(ctx context.Context, v View) (View, error) {
	v.Title = strings.TrimSpace(v.Title)
	if v.Title == "" {
		return v, NewError(Validation, "title is required")
	}
	if utf8.RuneCountInString(v.Title) > 100 {
		return v, NewError(Validation, "title must be at most 100 characters")
	}
	switch v.Width {
	case "":
		v.Width = WidthFull
	case WidthFull, WidthHalf:
	default:
		return v, NewError(Validation, "width %q is not valid; use full or half", v.Width)
	}
	v.Filter.Collection = ""
	v.Filter.Offset = 0
	if v.Limit < 0 || v.Limit > maxLimit {
		return v, NewError(Validation, "limit must be between 1 and %d", maxLimit)
	}
	switch v.Kind {
	case ViewList, ViewTable, ViewMetric, ViewBreakdown:
	default:
		return v, NewError(Validation, "kind %q is not valid; use list, table, metric or breakdown", v.Kind)
	}
	if v.Filter.Sort == SortRelevance && strings.TrimSpace(v.Filter.Query) == "" {
		return v, NewError(Validation, "sort \"relevance\" needs a text query")
	}
	probe := v.Filter
	if v.Kind == ViewMetric || v.Kind == ViewBreakdown {
		probe.Sort = ""
	}
	p, err := ev.compile(ctx, probe)
	if err != nil {
		return v, err
	}
	switch v.Kind {
	case ViewList, ViewTable:
		v.Op, v.Field, v.GroupBy = "", "", ""
		if v.Limit == 0 {
			v.Limit = defaultListLimit
			if v.Kind == ViewTable {
				v.Limit = defaultRowLimit
			}
		}
		if v.Kind == ViewList {
			v.Columns = nil
			break
		}
		cols, err := p.validateColumns(v.Columns)
		if err != nil {
			return v, err
		}
		v.Columns = cols
	case ViewMetric, ViewBreakdown:
		v.Columns, v.Limit = nil, 0
		v.Op = strings.ToLower(strings.TrimSpace(v.Op))
		if v.Op == "" {
			v.Op = OpCount
		}
		known := false
		for _, o := range aggOps {
			known = known || o == v.Op
		}
		if !known {
			return v, NewError(Validation, "op %q is not valid; use one of: %s", v.Op, strings.Join(aggOps, ", "))
		}
		if v.Op == OpCount {
			v.Field = ""
		} else if _, _, err := p.numericField(v.Field); err != nil {
			return v, err
		} else {
			v.Field = strings.TrimSpace(v.Field)
		}
		if v.Kind == ViewMetric {
			v.GroupBy = ""
			break
		}
		v.GroupBy = strings.TrimSpace(v.GroupBy)
		if v.GroupBy == "" {
			return v, NewError(Validation, "breakdown views need group_by: type, tag, author, day, week, month or a field key")
		}
		if _, _, _, _, err := p.groupExprs(v.GroupBy); err != nil {
			return v, err
		}
	}
	return v, nil
}

func (p *plan) validateColumns(cols []string) ([]string, error) {
	if len(cols) == 0 {
		return []string{"title", "type", "date"}, nil
	}
	if len(cols) > maxTableColumns {
		return nil, NewError(Validation, "a table can have at most %d columns", maxTableColumns)
	}
	out := make([]string, 0, len(cols))
	seen := map[string]bool{}
	for _, c := range cols {
		c = strings.TrimSpace(c)
		if seen[c] {
			continue
		}
		seen[c] = true
		builtin := false
		for _, b := range builtinColumns {
			builtin = builtin || b == c
		}
		if !builtin {
			found := false
			for _, t := range p.types {
				if _, ok := t.field(c); ok {
					found = true
				}
			}
			if !found {
				return nil, NewError(Validation, "unknown column %q; use %s or a field key (%s)", c, strings.Join(builtinColumns, ", "), p.fieldList())
			}
		}
		out = append(out, c)
	}
	return out, nil
}

// applyOverrides narrows a view filter with dashboard-wide overrides.
func applyOverrides(f Filter, o Overrides) Filter {
	if o.Range != "" || o.From != "" || o.To != "" {
		f.Range, f.From, f.To = o.Range, o.From, o.To
	}
	if o.Author != "" {
		f.Author = o.Author
	}
	if len(o.Tags) > 0 {
		f.Tags = append(append([]string{}, f.Tags...), o.Tags...)
	}
	if strings.TrimSpace(o.Query) != "" {
		if strings.TrimSpace(f.Query) == "" {
			f.Query = o.Query
		} else {
			f.andQueries = append(append([]string{}, f.andQueries...), o.Query)
		}
	}
	return f
}

// ComputeDashboard runs every view of a dashboard with the overrides applied.
// A view that fails reports its message in ViewResult.Error without failing
// the others; invalid overrides fail the whole call.
func (s *Service) ComputeDashboard(ctx context.Context, actor Actor, id string, o Overrides) (*DashboardResult, error) {
	d, err := s.GetDashboard(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	col, err := s.Authorize(ctx, actor, d.CollectionID, RoleViewer)
	if err != nil {
		return nil, err
	}
	ev, err := s.newEnv(ctx, actor, col)
	if err != nil {
		return nil, err
	}
	if _, err := ev.compile(ctx, applyOverrides(Filter{}, o)); err != nil {
		return nil, err
	}
	res := &DashboardResult{Dashboard: *d, Overrides: o, Views: make([]ViewResult, 0, len(d.Views))}
	for _, v := range d.Views {
		vr := ViewResult{Title: v.Title, Kind: v.Kind, Width: v.Width}
		if err := ev.computeView(ctx, v, o, &vr); err != nil {
			vr = ViewResult{Title: v.Title, Kind: v.Kind, Width: v.Width}
			if e, ok := AsError(err); ok {
				vr.Error = e.Message
			} else {
				vr.Error = "this view could not be computed"
			}
		}
		res.Views = append(res.Views, vr)
	}
	return res, nil
}

func (ev *env) computeView(ctx context.Context, v View, o Overrides, vr *ViewResult) error {
	f := applyOverrides(v.Filter, o)
	switch v.Kind {
	case ViewList, ViewTable:
		f.Limit = v.Limit
		if f.Limit == 0 {
			f.Limit = defaultListLimit
		}
		r, err := ev.search(ctx, f)
		if err != nil {
			return err
		}
		vr.Entries, vr.Total, vr.Columns = r.Entries, r.Total, v.Columns
	case ViewMetric, ViewBreakdown:
		req := AggregateRequest{Filter: f, Op: v.Op, Field: v.Field}
		if v.Kind == ViewBreakdown {
			req.GroupBy = v.GroupBy
		}
		r, err := ev.aggregate(ctx, req)
		if err != nil {
			return err
		}
		vr.Op, vr.Field, vr.Value, vr.Count, vr.Total = r.Op, r.Field, r.Total, r.Count, r.Count
		vr.Groups, vr.Currency = r.Groups, r.Currency
	default:
		return NewError(Validation, "unknown view kind %q", v.Kind)
	}
	return nil
}
