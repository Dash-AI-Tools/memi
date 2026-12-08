package core

import "time"

// Filter is the shared filter model used by search, aggregation and dashboard
// views (design D4). All fields are optional.
type Filter struct {
	Collection string   `json:"collection,omitempty"`
	Query      string   `json:"query,omitempty"`
	Types      []string `json:"types,omitempty"`
	Tags       []string `json:"tags,omitempty"`
	Author     string   `json:"author,omitempty"`
	Assignee   string   `json:"assignee,omitempty"`
	Range      string   `json:"range,omitempty"`
	From       string   `json:"from,omitempty"`
	To         string   `json:"to,omitempty"`
	Where      []Where  `json:"where,omitempty"`
	Sort       string   `json:"sort,omitempty"`
	Limit      int      `json:"limit,omitempty"`
	Offset     int      `json:"offset,omitempty"`

	// andQueries are extra text queries that must also match (used by
	// dashboard-wide overrides); not part of the JSON model.
	andQueries []string
}

// Where is one condition on a type field: {"field":"done","op":"neq","value":true}.
type Where struct {
	Field string `json:"field"`
	Op    string `json:"op"`
	Value any    `json:"value,omitempty"`
}

// View kinds and widths.
const (
	ViewList      = "list"
	ViewTable     = "table"
	ViewMetric    = "metric"
	ViewBreakdown = "breakdown"

	WidthFull = "full"
	WidthHalf = "half"
)

// View is one panel of a dashboard, stored as an element of dashboards.views.
type View struct {
	Title   string   `json:"title"`
	Kind    string   `json:"kind"`
	Width   string   `json:"width"`
	Filter  Filter   `json:"filter"`
	Limit   int      `json:"limit,omitempty"`    // list/table row cap
	Columns []string `json:"columns,omitempty"`  // table columns
	Op      string   `json:"op,omitempty"`       // metric/breakdown: count|sum|avg|min|max
	Field   string   `json:"field,omitempty"`    // metric/breakdown numeric field
	GroupBy string   `json:"group_by,omitempty"` // breakdown dimension
}

// Dashboard is a named, ordered list of views.
type Dashboard struct {
	ID           string    `json:"id"`
	CollectionID string    `json:"collection_id"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	Views        []View    `json:"views"`
	Position     int       `json:"position"`
	CreatedBy    string    `json:"created_by,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}
