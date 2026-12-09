package mcpserver

import (
	"strings"

	"github.com/Dash-AI-Tools/memi/internal/core"
)

// whereIn is one condition on a type field.
type whereIn struct {
	Field string `json:"field" jsonschema:"Key of a field defined by the entry types (see list_types), for example amount or category."`
	Op    string `json:"op" jsonschema:"Comparison: eq, neq, gt, gte, lt, lte, contains (text substring, or element of a multiselect), exists, not_exists."`
	Value any    `json:"value,omitempty" jsonschema:"Value to compare with (string, number or boolean); not needed for exists and not_exists."`
}

// filterIn is the shared filter model as tool arguments.
type filterIn struct {
	Query    string    `json:"query,omitempty" jsonschema:"Full-text query over titles, bodies and text fields. Supports quoted phrases, OR and -exclusion, for example: dentist -cancelled."`
	Types    []string  `json:"types,omitempty" jsonschema:"Only these entry type keys (see list_types)."`
	Tags     []string  `json:"tags,omitempty" jsonschema:"Only entries having all of these tags."`
	Author   string    `json:"author,omitempty" jsonschema:"Only entries created by this collection member: their name, or me for yourself."`
	Assignee string    `json:"assignee,omitempty" jsonschema:"Only entries assigned to this person (me, a name or email) or agent (agent:<token name>, or agent:me for yourself); nobody for unassigned entries."`
	Range    string    `json:"range,omitempty" jsonschema:"Relative date range over the entry's primary date: today, yesterday, this_week, last_week, this_month, last_month, this_year, last_7d, last_30d, next_7d, next_30d, upcoming (from now on), past (before now). Weeks start Monday; days are in the collection timezone. Use from/to instead for explicit dates."`
	From     string    `json:"from,omitempty" jsonschema:"Earliest primary date, inclusive: YYYY-MM-DD or RFC 3339 datetime."`
	To       string    `json:"to,omitempty" jsonschema:"Latest primary date, inclusive (a date covers the whole day): YYYY-MM-DD or RFC 3339 datetime."`
	Where    []whereIn `json:"where,omitempty" jsonschema:"Conditions on type fields, all of which must hold, for example [{field: done, op: neq, value: true}]."`
}

func (f filterIn) toCore() core.Filter {
	out := core.Filter{Query: f.Query, Types: f.Types, Tags: f.Tags, Author: f.Author, Assignee: f.Assignee, Range: f.Range, From: f.From, To: f.To}
	for _, w := range f.Where {
		out.Where = append(out.Where, core.Where{Field: w.Field, Op: w.Op, Value: w.Value})
	}
	return out
}

type collectionArg struct {
	Collection string `json:"collection,omitempty" jsonschema:"Collection slug, name or id. Omit to use your default collection (see whoami)."`
}

type emptyIn struct{}

type createCollectionIn struct {
	Name        string `json:"name" jsonschema:"Display name, up to 100 characters, for example Family trip 2027. The slug is derived from it."`
	Description string `json:"description,omitempty" jsonschema:"What the collection is for, up to 1000 characters."`
	Timezone    string `json:"timezone,omitempty" jsonschema:"IANA timezone such as Europe/Madrid; defaults to the server default."`
	Currency    string `json:"currency,omitempty" jsonschema:"3-letter ISO 4217 code such as EUR for money fields; defaults to the server default."`
}

type fieldIn struct {
	Key      string   `json:"key" jsonschema:"Field key: 1-32 lowercase letters, digits or underscores, starting with a letter, for example amount."`
	Label    string   `json:"label,omitempty" jsonschema:"Human label; defaults to the capitalised key."`
	Kind     string   `json:"kind" jsonschema:"One of: text, longtext, number, money (amount in the collection currency), date, datetime, boolean, select, multiselect, person (a collection member), url."`
	Required bool     `json:"required,omitempty" jsonschema:"Whether entries of this type must provide the field."`
	Options  []string `json:"options,omitempty" jsonschema:"Allowed values; required for select and multiselect, not allowed otherwise."`
	Currency string   `json:"currency,omitempty" jsonschema:"Money fields only: ISO 4217 code overriding the collection currency."`
}

type saveTypeIn struct {
	collectionArg
	Key         string    `json:"key" jsonschema:"Type key: 1-32 lowercase letters, digits or underscores, starting with a letter, for example pet_vet. An existing key replaces that type's definition (existing entries are kept)."`
	Name        string    `json:"name" jsonschema:"Display name, for example Vet visit."`
	Description string    `json:"description,omitempty" jsonschema:"When to use this type; shown to agents in list_types."`
	Icon        string    `json:"icon,omitempty" jsonschema:"A single emoji."`
	Color       string    `json:"color,omitempty" jsonschema:"Hex color such as #2563eb."`
	DateField   string    `json:"date_field,omitempty" jsonschema:"Key of a date or datetime field in fields that drives the entry's primary date (used by range, from and to)."`
	Fields      []fieldIn `json:"fields" jsonschema:"The typed attributes of the type; may be empty."`
}

type rememberIn struct {
	collectionArg
	Type      string         `json:"type" jsonschema:"Entry type key from list_types, for example expense or note. Choose the most specific type."`
	Title     string         `json:"title,omitempty" jsonschema:"Short title (max 300 characters). Give a title or a body."`
	Body      string         `json:"body,omitempty" jsonschema:"Free text details (markdown allowed)."`
	Data      map[string]any `json:"data,omitempty" jsonschema:"The type's attributes keyed by field key, for example {amount: 23.1, category: health}. Required fields of the type must be present; select values must be one of the field's options."`
	Tags      []string       `json:"tags,omitempty" jsonschema:"Free-form topic tags, lowercase, for example [health, trip-2026]."`
	Date      string         `json:"date,omitempty" jsonschema:"Primary date as YYYY-MM-DD or RFC 3339 datetime. Sets the type's date field when it has one; defaults to now."`
	Assignees []string       `json:"assignees,omitempty" jsonschema:"Who should act on the entry: people (me, a member name, email or user id) and agents (agent: plus an API token name, for example agent:Claude on laptop, or agent:me for yourself)."`
}

type searchIn struct {
	collectionArg
	filterIn
	Sort   string `json:"sort,omitempty" jsonschema:"Sort order: date_desc (default), date_asc, created_desc, updated_desc or relevance (best text match first; needs query)."`
	Limit  int    `json:"limit,omitempty" jsonschema:"Page size, default 20, max 200."`
	Offset int    `json:"offset,omitempty" jsonschema:"Number of results to skip, for paging."`
}

type idIn struct {
	ID string `json:"id" jsonschema:"Entry id (uuid)."`
}

type updateEntryIn struct {
	ID        string         `json:"id" jsonschema:"Entry id (uuid)."`
	Type      *string        `json:"type,omitempty" jsonschema:"Change the entry type key; the merged data is revalidated against the new type."`
	Title     *string        `json:"title,omitempty" jsonschema:"New title."`
	Body      *string        `json:"body,omitempty" jsonschema:"New body (replaces the old one; empty string clears it)."`
	Data      map[string]any `json:"data,omitempty" jsonschema:"Data keys to change. They are merged into the existing data; a null value clears that field."`
	Tags      *[]string      `json:"tags,omitempty" jsonschema:"Replaces all tags; an empty list removes them."`
	Date      *string        `json:"date,omitempty" jsonschema:"New primary date, YYYY-MM-DD or RFC 3339 datetime."`
	Assignees *[]string      `json:"assignees,omitempty" jsonschema:"Replaces the whole assignee set; an empty list unassigns everyone. Who should act on the entry: people (me, a member name, email or user id) and agents (agent: plus an API token name, for example agent:Claude on laptop, or agent:me for yourself)."`
}

type annotateIn struct {
	EntryID string `json:"entry_id" jsonschema:"Id of the entry to annotate."`
	Text    string `json:"text" jsonschema:"The note, plain text up to 10000 characters, for example: Paid by card, receipt attached."`
}

type annotationIDIn struct {
	ID string `json:"id" jsonschema:"Annotation id (from get_entry)."`
}

type attachIn struct {
	EntryID       string `json:"entry_id" jsonschema:"Id of the entry to attach the file to."`
	Filename      string `json:"filename" jsonschema:"File name with extension, for example receipt.pdf."`
	ContentBase64 string `json:"content_base64" jsonschema:"File content encoded as standard base64 (no data: URL prefix)."`
	ContentType   string `json:"content_type,omitempty" jsonschema:"MIME type; detected from the content when omitted."`
}

type aggregateIn struct {
	collectionArg
	filterIn
	Op      string `json:"op" jsonschema:"Operation: count, sum, avg, min or max. sum, avg, min and max need field."`
	Field   string `json:"field,omitempty" jsonschema:"Number or money field key to aggregate, for example amount; required unless op is count."`
	GroupBy string `json:"group_by,omitempty" jsonschema:"Optional grouping: type, tag, author, day, week, month, or a field key of a select, person, boolean, text or date field (for example category)."`
}

type getDashboardIn struct {
	ID     string   `json:"id" jsonschema:"Dashboard id from list_dashboards."`
	Range  string   `json:"range,omitempty" jsonschema:"Override every view's date range: today, yesterday, this_week, last_week, this_month, last_month, this_year, last_7d, last_30d, next_7d, next_30d, upcoming, past."`
	From   string   `json:"from,omitempty" jsonschema:"Override every view's earliest date (YYYY-MM-DD)."`
	To     string   `json:"to,omitempty" jsonschema:"Override every view's latest date (YYYY-MM-DD)."`
	Author string   `json:"author,omitempty" jsonschema:"Restrict every view to this member (name, or me)."`
	Tags   []string `json:"tags,omitempty" jsonschema:"Additional tags every view must have."`
	Query  string   `json:"query,omitempty" jsonschema:"Additional text query every view must match."`
}

type viewFilterIn struct {
	filterIn
	Sort string `json:"sort,omitempty" jsonschema:"Sort order: date_desc, date_asc, created_desc, updated_desc or relevance."`
}

type viewIn struct {
	Title   string       `json:"title" jsonschema:"Panel title."`
	Kind    string       `json:"kind" jsonschema:"list (entries), table (entries as rows with columns), metric (one number) or breakdown (number per group)."`
	Width   string       `json:"width,omitempty" jsonschema:"full (default) or half."`
	Filter  viewFilterIn `json:"filter" jsonschema:"Which entries the panel covers; same model as search. Use an empty object for all entries."`
	Limit   int          `json:"limit,omitempty" jsonschema:"Row cap for list and table views."`
	Columns []string     `json:"columns,omitempty" jsonschema:"Table columns: title, type, date, author, tags or any field key."`
	Op      string       `json:"op,omitempty" jsonschema:"metric and breakdown: count, sum, avg, min or max."`
	Field   string       `json:"field,omitempty" jsonschema:"metric and breakdown: number or money field key (needed unless op is count)."`
	GroupBy string       `json:"group_by,omitempty" jsonschema:"breakdown: type, tag, author, day, week, month or a field key."`
}

type saveDashboardIn struct {
	collectionArg
	ID          string   `json:"id,omitempty" jsonschema:"Id of an existing dashboard to replace; omit to create a new dashboard."`
	Name        string   `json:"name" jsonschema:"Dashboard name."`
	Description string   `json:"description,omitempty" jsonschema:"What the dashboard shows."`
	Views       []viewIn `json:"views" jsonschema:"The panels, in order. Replaces all existing views when updating."`
}

func (v viewIn) toCore() core.View {
	f := v.Filter.filterIn.toCore()
	f.Sort = v.Filter.Sort
	return core.View{Title: v.Title, Kind: v.Kind, Width: v.Width, Filter: f, Limit: v.Limit,
		Columns: v.Columns, Op: v.Op, Field: v.Field, GroupBy: v.GroupBy}
}

func (t saveTypeIn) toCore() core.TypeInput {
	in := core.TypeInput{Key: t.Key, Name: t.Name, Description: t.Description, Icon: t.Icon, Color: t.Color, DateField: t.DateField}
	for _, f := range t.Fields {
		in.Fields = append(in.Fields, core.FieldDef{Key: f.Key, Label: f.Label, Kind: core.FieldKind(strings.ToLower(f.Kind)),
			Required: f.Required, Options: f.Options, Currency: f.Currency})
	}
	return in
}
