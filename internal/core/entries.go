package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const (
	maxTitleLen = 300
	maxBodyLen  = 100000
	maxTags     = 32
	maxTagLen   = 64
)

// Entry is one memory. People maps user ids found in the entry's person
// fields to display names so adapters can render them.
type Entry struct {
	ID              string            `json:"id"`
	CollectionID    string            `json:"collection_id"`
	Type            string            `json:"type"` // type key
	TypeName        string            `json:"type_name"`
	TypeIcon        string            `json:"type_icon"`
	Title           string            `json:"title"`
	Body            string            `json:"body"`
	Data            map[string]any    `json:"data"`
	Tags            []string          `json:"tags"`
	At              time.Time         `json:"at"` // primary date
	CreatedBy       string            `json:"created_by,omitempty"`
	AuthorName      string            `json:"author_name,omitempty"`
	CreatedVia      string            `json:"created_via"`
	TokenID         string            `json:"token_id,omitempty"`
	UpdatedBy       string            `json:"updated_by,omitempty"`
	UpdatedByName   string            `json:"updated_by_name,omitempty"`
	CreatedAt       time.Time         `json:"created_at"`
	UpdatedAt       time.Time         `json:"updated_at"`
	AttachmentCount int               `json:"attachment_count"`
	AnnotationCount int               `json:"annotation_count"`
	Assignees       []Assignee        `json:"assignees"`
	People          map[string]string `json:"people,omitempty"`
}

// CreateEntryInput is the data for a new entry. Date is a convenience: it is
// written into the type's date field when the type has one, otherwise it sets
// the primary date directly.
type CreateEntryInput struct {
	Type  string         `json:"type"`
	Title string         `json:"title,omitempty"`
	Body  string         `json:"body,omitempty"`
	Data  map[string]any `json:"data,omitempty"`
	Tags  []string       `json:"tags,omitempty"`
	Date  string         `json:"date,omitempty"`
	// Assignees are people ("me", email, name or user id) and agents
	// ("agent:" plus a token name or id, or "agent:me").
	Assignees []string `json:"assignees,omitempty"`
}

// UpdateEntryInput holds optional changes; nil/absent fields are untouched.
// Data is merged into the stored data (a null or empty value clears a field).
type UpdateEntryInput struct {
	Type  *string        `json:"type,omitempty"`
	Title *string        `json:"title,omitempty"`
	Body  *string        `json:"body,omitempty"`
	Data  map[string]any `json:"data,omitempty"`
	Tags  *[]string      `json:"tags,omitempty"`
	Date  *string        `json:"date,omitempty"`
	// Assignees replaces the assignee set; an empty list clears it.
	Assignees *[]string `json:"assignees,omitempty"`
}

const entrySelect = `SELECT e.id, e.collection_id, t.key, t.name, t.icon, t.fields, e.title, e.body, e.data, e.tags, e.at,
	coalesce(e.created_by::text, ''), coalesce(cu.name, ''), e.created_via, coalesce(e.token_id::text, ''),
	coalesce(e.updated_by::text, ''), coalesce(uu.name, ''), e.created_at, e.updated_at,
	(SELECT count(*) FROM attachments a WHERE a.entry_id = e.id),
	(SELECT count(*) FROM entry_annotations n WHERE n.entry_id = e.id)
	FROM entries e JOIN entry_types t ON t.id = e.type_id
	LEFT JOIN users cu ON cu.id = e.created_by LEFT JOIN users uu ON uu.id = e.updated_by`

func collectEntries(ctx context.Context, q querier, sql string, args ...any) ([]Entry, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Entry{}
	var defs [][]FieldDef
	for rows.Next() {
		var e Entry
		var raw []byte
		if err := rows.Scan(&e.ID, &e.CollectionID, &e.Type, &e.TypeName, &e.TypeIcon, &raw, &e.Title, &e.Body, &e.Data,
			&e.Tags, &e.At, &e.CreatedBy, &e.AuthorName, &e.CreatedVia, &e.TokenID, &e.UpdatedBy, &e.UpdatedByName,
			&e.CreatedAt, &e.UpdatedAt, &e.AttachmentCount, &e.AnnotationCount); err != nil {
			return nil, err
		}
		var fields []FieldDef
		if err := json.Unmarshal(raw, &fields); err != nil {
			return nil, err
		}
		if e.Data == nil {
			e.Data = map[string]any{}
		}
		if e.Tags == nil {
			e.Tags = []string{}
		}
		out = append(out, e)
		defs = append(defs, fields)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if err := fillPeople(ctx, q, out, defs); err != nil {
		return nil, err
	}
	return out, fillAssignees(ctx, q, out)
}

// fillPeople resolves user ids stored in person fields to display names.
func fillPeople(ctx context.Context, q querier, entries []Entry, defs [][]FieldDef) error {
	want := map[string]bool{}
	for i, e := range entries {
		for _, f := range defs[i] {
			if f.Kind != KindPerson {
				continue
			}
			if id, ok := e.Data[f.Key].(string); ok && ValidUUID(id) {
				want[id] = true
			}
		}
	}
	if len(want) == 0 {
		return nil
	}
	ids := make([]string, 0, len(want))
	for id := range want {
		ids = append(ids, id)
	}
	rows, err := q.Query(ctx, `SELECT id::text, name FROM users WHERE id = ANY($1::uuid[])`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	names := map[string]string{}
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return err
		}
		names[id] = name
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range entries {
		for _, f := range defs[i] {
			if f.Kind != KindPerson {
				continue
			}
			if id, ok := entries[i].Data[f.Key].(string); ok && names[id] != "" {
				if entries[i].People == nil {
					entries[i].People = map[string]string{}
				}
				entries[i].People[id] = names[id]
			}
		}
	}
	return nil
}

func normalizeTags(in []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, t := range in {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" || seen[t] {
			continue
		}
		if utf8.RuneCountInString(t) > maxTagLen {
			return nil, NewValidation("invalid tags", map[string]string{"tags": fmt.Sprintf("tag %q is longer than %d characters", t, maxTagLen)})
		}
		seen[t] = true
		out = append(out, t)
	}
	if len(out) > maxTags {
		return nil, NewValidation("invalid tags", map[string]string{"tags": fmt.Sprintf("at most %d tags per entry (got %d)", maxTags, len(out))})
	}
	return out, nil
}

func checkText(title, body string) error {
	fe := map[string]string{}
	if utf8.RuneCountInString(title) > maxTitleLen {
		fe["title"] = fmt.Sprintf("must be at most %d characters", maxTitleLen)
	}
	if utf8.RuneCountInString(body) > maxBodyLen {
		fe["body"] = fmt.Sprintf("must be at most %d characters", maxBodyLen)
	}
	if len(fe) == 0 && title == "" && body == "" {
		fe["title"] = "give the entry a title or a body"
		fe["body"] = "give the entry a title or a body"
	}
	if len(fe) > 0 {
		return NewValidation("invalid entry", fe)
	}
	return nil
}

// applyDate folds the "date" convenience into data or returns an explicit
// primary date when the type has no date field.
func (e *env) applyDate(t *EntryType, data map[string]any, date string) (*time.Time, error) {
	date = strings.TrimSpace(date)
	if date == "" {
		return nil, nil
	}
	if t.DateField != "" {
		if _, set := data[t.DateField]; !set {
			data[t.DateField] = date
		}
		return nil, nil
	}
	d, ok := parseDateTime(date, e.loc)
	if !ok {
		return nil, NewValidation("invalid date", map[string]string{"date": fmt.Sprintf("%q is not a date; use YYYY-MM-DD or an RFC 3339 datetime", date)})
	}
	return &d, nil
}

// CreateEntry stores a new entry in the collection (editor role).
func (s *Service) CreateEntry(ctx context.Context, actor Actor, collectionID string, in CreateEntryInput) (*Entry, error) {
	col, err := s.Authorize(ctx, actor, collectionID, RoleEditor)
	if err != nil {
		return nil, err
	}
	ev, err := s.newEnv(ctx, actor, col)
	if err != nil {
		return nil, err
	}
	t, err := ev.typeByKey(in.Type)
	if err != nil {
		return nil, err
	}
	title, body := strings.TrimSpace(in.Title), strings.TrimSpace(in.Body)
	if err := checkText(title, body); err != nil {
		return nil, err
	}
	tags, err := normalizeTags(in.Tags)
	if err != nil {
		return nil, err
	}
	input := make(map[string]any, len(in.Data)+1)
	for k, v := range in.Data {
		input[k] = v
	}
	explicit, err := ev.applyDate(t, input, in.Date)
	if err != nil {
		return nil, err
	}
	data, err := ev.validateData(ctx, t, nil, input)
	if err != nil {
		return nil, err
	}
	assignees, err := ev.resolveAssignees(ctx, in.Assignees)
	if err != nil {
		return nil, err
	}
	at := ev.now
	if d, ok := ev.primaryDate(t, data); ok {
		at = d
	} else if explicit != nil {
		at = *explicit
	}
	raw, _ := json.Marshal(data)
	var id string
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO entries (collection_id, type_id, title, body, data, tags, at, created_by, token_id, created_via, updated_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $8) RETURNING id`,
			col.ID, t.ID, title, body, raw, tags, at, actor.UserID, nullIfEmpty(actor.TokenID), actor.Via()).Scan(&id); err != nil {
			return err
		}
		return setAssignees(ctx, tx, id, assignees)
	})
	if err != nil {
		return nil, err
	}
	return s.entryByID(ctx, id)
}

func (s *Service) entryByID(ctx context.Context, id string) (*Entry, error) {
	es, err := collectEntries(ctx, s.pool, entrySelect+` WHERE e.id = $1`, id)
	if err != nil {
		return nil, err
	}
	if len(es) == 0 {
		return nil, NewError(NotFound, "entry not found")
	}
	return &es[0], nil
}

// authorizeEntry checks the actor's access to the entry's collection and
// returns the collection. Malformed ids and non-members get NotFound.
func (s *Service) authorizeEntry(ctx context.Context, actor Actor, entryID string, min Role) (*Collection, error) {
	if min.rank() > RoleViewer.rank() {
		if err := actor.requireWrite(); err != nil {
			return nil, err
		}
	}
	notFound := NewError(NotFound, "entry not found")
	if !ValidUUID(entryID) {
		return nil, notFound
	}
	var cid string
	if err := s.pool.QueryRow(ctx, `SELECT collection_id FROM entries WHERE id = $1`, entryID).Scan(&cid); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, notFound
		}
		return nil, err
	}
	col, err := s.Authorize(ctx, actor, cid, min)
	if IsKind(err, NotFound) {
		return nil, notFound
	}
	return col, err
}

// GetEntry returns one entry by id (any member).
func (s *Service) GetEntry(ctx context.Context, actor Actor, entryID string) (*Entry, error) {
	if _, err := s.authorizeEntry(ctx, actor, entryID, RoleViewer); err != nil {
		return nil, err
	}
	return s.entryByID(ctx, entryID)
}

// UpdateEntry applies a partial update (editor role). Changing the type
// revalidates the merged data against the new type.
func (s *Service) UpdateEntry(ctx context.Context, actor Actor, entryID string, in UpdateEntryInput) (*Entry, error) {
	col, err := s.authorizeEntry(ctx, actor, entryID, RoleEditor)
	if err != nil {
		return nil, err
	}
	cur, err := s.entryByID(ctx, entryID)
	if err != nil {
		return nil, err
	}
	ev, err := s.newEnv(ctx, actor, col)
	if err != nil {
		return nil, err
	}
	typeKey := cur.Type
	if in.Type != nil && strings.TrimSpace(*in.Type) != "" {
		typeKey = *in.Type
	}
	t, err := ev.typeByKey(typeKey)
	if err != nil {
		return nil, err
	}
	title, body, tags := cur.Title, cur.Body, cur.Tags
	if in.Title != nil {
		title = strings.TrimSpace(*in.Title)
	}
	if in.Body != nil {
		body = strings.TrimSpace(*in.Body)
	}
	if err := checkText(title, body); err != nil {
		return nil, err
	}
	if in.Tags != nil {
		if tags, err = normalizeTags(*in.Tags); err != nil {
			return nil, err
		}
	}
	input := make(map[string]any, len(in.Data)+1)
	for k, v := range in.Data {
		input[k] = v
	}
	var explicit *time.Time
	if in.Date != nil {
		if explicit, err = ev.applyDate(t, input, *in.Date); err != nil {
			return nil, err
		}
	}
	data, err := ev.validateData(ctx, t, cur.Data, input)
	if err != nil {
		return nil, err
	}
	var assignees []assigneeRef
	if in.Assignees != nil {
		if assignees, err = ev.resolveAssignees(ctx, *in.Assignees); err != nil {
			return nil, err
		}
	}
	at := cur.At
	if d, ok := ev.primaryDate(t, data); ok {
		at = d
	} else if explicit != nil {
		at = *explicit
	} else if oldT, err := ev.typeByKey(cur.Type); err == nil {
		// The date came from the previous type's date field, which is now
		// cleared or no longer the type's date field: the primary date falls
		// back to the creation time.
		if _, derived := ev.primaryDate(oldT, cur.Data); derived {
			at = cur.CreatedAt
		}
	}
	raw, _ := json.Marshal(data)
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			UPDATE entries SET type_id = $2, title = $3, body = $4, data = $5, tags = $6, at = $7,
				updated_by = $8, updated_at = now() WHERE id = $1`,
			entryID, t.ID, title, body, raw, tags, at, actor.UserID); err != nil {
			return err
		}
		if in.Assignees == nil {
			return nil
		}
		return setAssignees(ctx, tx, entryID, assignees)
	})
	if err != nil {
		return nil, err
	}
	return s.entryByID(ctx, entryID)
}

// DeleteEntry permanently removes an entry with its attachments, annotations
// and assignees (editor role).
func (s *Service) DeleteEntry(ctx context.Context, actor Actor, entryID string) error {
	if _, err := s.authorizeEntry(ctx, actor, entryID, RoleEditor); err != nil {
		return err
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM entries WHERE id = $1`, entryID); err != nil {
		return err
	}
	s.nudgePurge()
	return nil
}
