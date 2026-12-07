package core

import "time"

// FieldKind is the data kind of an entry-type field.
type FieldKind string

// Supported field kinds.
const (
	KindText        FieldKind = "text"
	KindLongText    FieldKind = "longtext"
	KindNumber      FieldKind = "number"
	KindMoney       FieldKind = "money"
	KindDate        FieldKind = "date"
	KindDateTime    FieldKind = "datetime"
	KindBoolean     FieldKind = "boolean"
	KindSelect      FieldKind = "select"
	KindMultiSelect FieldKind = "multiselect"
	KindPerson      FieldKind = "person"
	KindURL         FieldKind = "url"
)

// FieldDef defines one typed attribute of an entry type. It is stored as an
// element of entry_types.fields (JSONB).
type FieldDef struct {
	Key      string    `json:"key"`
	Label    string    `json:"label"`
	Kind     FieldKind `json:"kind"`
	Required bool      `json:"required,omitempty"`
	Options  []string  `json:"options,omitempty"`  // select / multiselect
	Currency string    `json:"currency,omitempty"` // money: overrides the collection currency
}

// EntryType is a per-collection kind of memory (event, expense, ...).
type EntryType struct {
	ID           string     `json:"id"`
	CollectionID string     `json:"collection_id"`
	Key          string     `json:"key"`
	Name         string     `json:"name"`
	Description  string     `json:"description"`
	Icon         string     `json:"icon"`
	Color        string     `json:"color"`
	DateField    string     `json:"date_field"` // key of the primary date field, or ""
	Fields       []FieldDef `json:"fields"`
	Position     int        `json:"position"`
	EntryCount   int        `json:"entry_count"` // populated by ListTypes and GetType
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}
