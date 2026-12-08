package mcpserver

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Dash-AI-Tools/memi/internal/core"
)

const excerptLen = 500

// ---- outputs ----------------------------------------------------------

type memberOut struct {
	Name string `json:"name" jsonschema:"member display name"`
	Role string `json:"role" jsonschema:"owner, editor or viewer"`
}

type collectionOut struct {
	ID          string      `json:"id" jsonschema:"collection id"`
	Slug        string      `json:"slug" jsonschema:"short unique name; pass it as the collection parameter"`
	Name        string      `json:"name" jsonschema:"display name"`
	Description string      `json:"description,omitempty" jsonschema:"what the collection is for"`
	Role        string      `json:"role" jsonschema:"your role: owner, editor or viewer"`
	Timezone    string      `json:"timezone" jsonschema:"IANA timezone used for dates and ranges"`
	Currency    string      `json:"currency" jsonschema:"ISO 4217 currency of all money amounts"`
	Personal    bool        `json:"personal" jsonschema:"true for the owner's personal collection"`
	Members     []memberOut `json:"members,omitempty" jsonschema:"people who can access the collection"`
	Agents      []agentOut  `json:"agents,omitempty" jsonschema:"members' API tokens; entries can be assigned to them"`
}

type agentOut struct {
	Name  string `json:"name" jsonschema:"API token name"`
	Owner string `json:"owner" jsonschema:"member who owns the token"`
	Ref   string `json:"ref" jsonschema:"reference to pass in assignees: agent: plus the token id"`
}

type fieldOut struct {
	Key      string   `json:"key" jsonschema:"field key to use inside data"`
	Label    string   `json:"label" jsonschema:"human label"`
	Kind     string   `json:"kind" jsonschema:"text, longtext, number, money, date, datetime, boolean, select, multiselect, person or url"`
	Required bool     `json:"required,omitempty" jsonschema:"must be present in data"`
	Options  []string `json:"options,omitempty" jsonschema:"allowed values for select and multiselect fields"`
	Currency string   `json:"currency,omitempty" jsonschema:"money fields: currency override; empty means the collection currency"`
}

type typeOut struct {
	Key         string     `json:"key" jsonschema:"type key to pass as type"`
	Name        string     `json:"name" jsonschema:"display name"`
	Description string     `json:"description,omitempty" jsonschema:"when to use this type"`
	Icon        string     `json:"icon,omitempty" jsonschema:"emoji icon"`
	Color       string     `json:"color,omitempty" jsonschema:"display color"`
	DateField   string     `json:"date_field,omitempty" jsonschema:"key of the field that holds the entry's primary date, if any"`
	EntryCount  int        `json:"entry_count" jsonschema:"number of entries of this type"`
	Fields      []fieldOut `json:"fields" jsonschema:"typed attributes stored in data"`
}

type attachmentOut struct {
	ID          string `json:"id" jsonschema:"attachment id"`
	Filename    string `json:"filename" jsonschema:"file name"`
	ContentType string `json:"content_type" jsonschema:"MIME type"`
	SizeBytes   int64  `json:"size_bytes" jsonschema:"size in bytes"`
	URL         string `json:"url" jsonschema:"download URL; requests need the same Authorization: Bearer header"`
}

type assigneeOut struct {
	Kind  string `json:"kind" jsonschema:"person or agent"`
	Name  string `json:"name" jsonschema:"member name, or API token name for agents"`
	Owner string `json:"owner,omitempty" jsonschema:"agents: the member who owns the token"`
	Ref   string `json:"ref" jsonschema:"reference to pass in assignees or the assignee filter"`
}

type annotationOut struct {
	ID        string `json:"id" jsonschema:"annotation id"`
	Text      string `json:"text" jsonschema:"the note"`
	Author    string `json:"author" jsonschema:"name of the person who wrote it"`
	TokenName string `json:"token_name" jsonschema:"name of the API token used, or web"`
	CreatedAt string `json:"created_at" jsonschema:"creation time, RFC 3339"`
}

type entryOut struct {
	ID              string          `json:"id" jsonschema:"entry id"`
	CollectionID    string          `json:"collection_id" jsonschema:"id of the collection holding the entry"`
	Type            string          `json:"type" jsonschema:"entry type key"`
	Title           string          `json:"title" jsonschema:"short title"`
	Body            string          `json:"body" jsonschema:"text; truncated to 500 characters in search results, full in get_entry"`
	Data            map[string]any  `json:"data" jsonschema:"typed attributes keyed by the type's field keys"`
	Tags            []string        `json:"tags" jsonschema:"free-form topics"`
	Date            string          `json:"date" jsonschema:"primary date as RFC 3339 (UTC)"`
	Author          string          `json:"author" jsonschema:"name of the person who created it"`
	TokenName       string          `json:"token_name" jsonschema:"name of the API token that created it, or web"`
	CreatedAt       string          `json:"created_at" jsonschema:"creation time, RFC 3339"`
	UpdatedAt       string          `json:"updated_at" jsonschema:"last update time, RFC 3339"`
	AttachmentCount int             `json:"attachment_count" jsonschema:"number of attached files"`
	Assignees       []assigneeOut   `json:"assignees" jsonschema:"people and agents the entry is assigned to"`
	AnnotationCount int             `json:"annotation_count" jsonschema:"number of notes appended with annotate"`
	Attachments     []attachmentOut `json:"attachments,omitempty" jsonschema:"attached files (get_entry only)"`
	Annotations     []annotationOut `json:"annotations,omitempty" jsonschema:"notes, oldest first (get_entry only)"`
}

type groupOut struct {
	Key   string  `json:"key" jsonschema:"group key"`
	Label string  `json:"label" jsonschema:"group label"`
	Value float64 `json:"value" jsonschema:"aggregated value of the group"`
	Count int     `json:"count" jsonschema:"entries in the group that contributed"`
}

type viewDefOut struct {
	Title   string   `json:"title" jsonschema:"panel title"`
	Kind    string   `json:"kind" jsonschema:"list, table, metric or breakdown"`
	Width   string   `json:"width" jsonschema:"full or half"`
	Filter  any      `json:"filter" jsonschema:"filter of the view (same model as search)"`
	Limit   int      `json:"limit,omitempty" jsonschema:"row cap for list and table"`
	Columns []string `json:"columns,omitempty" jsonschema:"table columns"`
	Op      string   `json:"op,omitempty" jsonschema:"metric and breakdown operation"`
	Field   string   `json:"field,omitempty" jsonschema:"metric and breakdown numeric field"`
	GroupBy string   `json:"group_by,omitempty" jsonschema:"breakdown dimension"`
}

type dashboardOut struct {
	ID          string       `json:"id" jsonschema:"dashboard id"`
	Name        string       `json:"name" jsonschema:"dashboard name"`
	Description string       `json:"description,omitempty" jsonschema:"what it shows"`
	Views       []viewDefOut `json:"views" jsonschema:"panel definitions"`
}

func excerpt(s string) string {
	r := []rune(s)
	if len(r) <= excerptLen {
		return s
	}
	return string(r[:excerptLen-1]) + "…"
}

func rfc3339(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// entryView converts a core entry; full keeps the whole body.
func entryView(e core.Entry, full bool) entryOut {
	body := e.Body
	if !full {
		body = excerpt(body)
	}
	data := e.Data
	if data == nil {
		data = map[string]any{}
	}
	tags := e.Tags
	if tags == nil {
		tags = []string{}
	}
	assignees := make([]assigneeOut, len(e.Assignees))
	for i, a := range e.Assignees {
		assignees[i] = assigneeOut{Kind: a.Kind, Name: a.Name, Owner: a.Owner, Ref: a.Ref()}
	}
	return entryOut{ID: e.ID, CollectionID: e.CollectionID, Type: e.Type, Title: e.Title, Body: body, Data: data, Tags: tags,
		Date: rfc3339(e.At), Author: e.AuthorName, TokenName: e.CreatedVia, CreatedAt: rfc3339(e.CreatedAt),
		UpdatedAt: rfc3339(e.UpdatedAt), AttachmentCount: e.AttachmentCount, Assignees: assignees,
		AnnotationCount: e.AnnotationCount}
}

func annotationView(a core.Annotation) annotationOut {
	return annotationOut{ID: a.ID, Text: a.Text, Author: a.AuthorName, TokenName: a.CreatedVia, CreatedAt: rfc3339(a.CreatedAt)}
}

// assigneeText lists assignees as "Luis, Claude on laptop (agent of Ana)".
func assigneeText(as []assigneeOut) string {
	parts := make([]string, len(as))
	for i, a := range as {
		parts[i] = a.Name
		if a.Kind == core.AssigneeAgent {
			parts[i] += " (agent of " + a.Owner + ")"
		}
	}
	return strings.Join(parts, ", ")
}

func annotationLine(a annotationOut) string {
	return fmt.Sprintf("- %s, %s via %s (id %s): %s", a.CreatedAt, a.Author, a.TokenName, a.ID, a.Text)
}

func entryViews(es []core.Entry, full bool) []entryOut {
	out := make([]entryOut, len(es))
	for i, e := range es {
		out[i] = entryView(e, full)
	}
	return out
}

func attachmentView(a core.Attachment) attachmentOut {
	return attachmentOut{ID: a.ID, Filename: a.Filename, ContentType: a.ContentType, SizeBytes: a.SizeBytes, URL: a.URL}
}

func collectionView(c core.Collection) collectionOut {
	return collectionOut{ID: c.ID, Slug: c.Slug, Name: c.Name, Description: c.Description, Role: string(c.Role),
		Timezone: c.Timezone, Currency: c.Currency, Personal: c.IsPersonal}
}

func typeView(t core.EntryType) typeOut {
	fields := make([]fieldOut, len(t.Fields))
	for i, f := range t.Fields {
		fields[i] = fieldOut{Key: f.Key, Label: f.Label, Kind: string(f.Kind), Required: f.Required, Options: f.Options, Currency: f.Currency}
	}
	return typeOut{Key: t.Key, Name: t.Name, Description: t.Description, Icon: t.Icon, Color: t.Color,
		DateField: t.DateField, EntryCount: t.EntryCount, Fields: fields}
}

func dashboardView(d core.Dashboard) dashboardOut {
	views := make([]viewDefOut, len(d.Views))
	for i, v := range d.Views {
		views[i] = viewDefOut{Title: v.Title, Kind: v.Kind, Width: v.Width, Filter: v.Filter, Limit: v.Limit,
			Columns: v.Columns, Op: v.Op, Field: v.Field, GroupBy: v.GroupBy}
	}
	return dashboardOut{ID: d.ID, Name: d.Name, Description: d.Description, Views: views}
}

func groupViews(gs []core.AggregateGroup) []groupOut {
	out := make([]groupOut, len(gs))
	for i, g := range gs {
		out[i] = groupOut{Key: g.Key, Label: g.Label, Value: g.Value, Count: g.Count}
	}
	return out
}

// ---- text renderings -----------------------------------------------------

func num(v float64) string {
	s := fmt.Sprintf("%.2f", v)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "" || s == "-" {
		return "0"
	}
	return s
}

func compactJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// entryLine is a one-entry summary used by search and dashboards.
func entryLine(e entryOut) string {
	var b strings.Builder
	title := e.Title
	if title == "" {
		title = excerpt(strings.TrimSpace(e.Body))
		if i := strings.IndexByte(title, '\n'); i >= 0 {
			title = title[:i]
		}
	}
	fmt.Fprintf(&b, "- %s [%s] %s (%s)", title, e.Type, e.Date[:10], e.ID)
	if len(e.Tags) > 0 {
		b.WriteString(" #" + strings.Join(e.Tags, " #"))
	}
	if len(e.Data) > 0 {
		b.WriteString(" " + compactJSON(e.Data))
	}
	if len(e.Assignees) > 0 {
		b.WriteString(" assigned to: " + assigneeText(e.Assignees))
	}
	if e.AttachmentCount > 0 {
		fmt.Fprintf(&b, " [%d attachment(s)]", e.AttachmentCount)
	}
	if e.AnnotationCount > 0 {
		fmt.Fprintf(&b, " [%d note(s)]", e.AnnotationCount)
	}
	return b.String()
}

func entryDetail(e entryOut) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s [%s] id=%s\ndate: %s\nby: %s (%s)\n", e.Title, e.Type, e.ID, e.Date, e.Author, e.TokenName)
	if len(e.Assignees) > 0 {
		fmt.Fprintf(&b, "assigned to: %s\n", assigneeText(e.Assignees))
	}
	if len(e.Tags) > 0 {
		fmt.Fprintf(&b, "tags: %s\n", strings.Join(e.Tags, ", "))
	}
	if len(e.Data) > 0 {
		fmt.Fprintf(&b, "data: %s\n", compactJSON(e.Data))
	}
	if e.Body != "" {
		fmt.Fprintf(&b, "\n%s\n", e.Body)
	}
	for _, a := range e.Attachments {
		fmt.Fprintf(&b, "attachment: %s (%s, %d bytes) %s\n", a.Filename, a.ContentType, a.SizeBytes, a.URL)
	}
	if len(e.Annotations) > 0 {
		b.WriteString("\nnotes:\n")
		for _, a := range e.Annotations {
			b.WriteString(annotationLine(a) + "\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func typeText(t typeOut) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s \"%s\"", t.Key, t.Name)
	if t.Description != "" {
		b.WriteString(": " + t.Description)
	}
	if t.DateField != "" {
		b.WriteString(" [date field: " + t.DateField + "]")
	}
	for _, f := range t.Fields {
		fmt.Fprintf(&b, "\n    - %s (%s", f.Key, f.Kind)
		if f.Required {
			b.WriteString(", required")
		}
		if len(f.Options) > 0 {
			b.WriteString(": " + strings.Join(f.Options, " | "))
		}
		b.WriteString(")")
	}
	return b.String()
}
