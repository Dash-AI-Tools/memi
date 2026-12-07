package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

var keyRE = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

var colorRE = regexp.MustCompile(`^(#[0-9a-fA-F]{3,8}|[a-z]{3,20})$`)

const maxFieldsPerType = 50

var allKinds = []FieldKind{KindText, KindLongText, KindNumber, KindMoney, KindDate, KindDateTime,
	KindBoolean, KindSelect, KindMultiSelect, KindPerson, KindURL}

func validKind(k FieldKind) bool {
	for _, v := range allKinds {
		if v == k {
			return true
		}
	}
	return false
}

func kindList() string {
	parts := make([]string, len(allKinds))
	for i, k := range allKinds {
		parts[i] = string(k)
	}
	return strings.Join(parts, ", ")
}

// TypeInput defines an entry type for CreateType and SaveType.
type TypeInput struct {
	Key         string     `json:"key"`
	Name        string     `json:"name"`
	Description string     `json:"description,omitempty"`
	Icon        string     `json:"icon,omitempty"`
	Color       string     `json:"color,omitempty"`
	DateField   string     `json:"date_field,omitempty"`
	Fields      []FieldDef `json:"fields"`
}

// TypeUpdate holds optional changes for UpdateType; nil fields are left alone.
// Fields replaces the whole field list when set.
type TypeUpdate struct {
	Name        *string     `json:"name,omitempty"`
	Description *string     `json:"description,omitempty"`
	Icon        *string     `json:"icon,omitempty"`
	Color       *string     `json:"color,omitempty"`
	DateField   *string     `json:"date_field,omitempty"`
	Fields      *[]FieldDef `json:"fields,omitempty"`
}

// normalizeType validates and normalizes a type definition. Problems are
// reported per field in the returned error.
func normalizeType(in TypeInput) (TypeInput, error) {
	fe := map[string]string{}
	in.Key = strings.TrimSpace(in.Key)
	if !keyRE.MatchString(in.Key) {
		fe["key"] = fmt.Sprintf("%q is not a valid key: use 1-32 lowercase letters, digits or underscores, starting with a letter (for example \"pet_vet\")", in.Key)
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		fe["name"] = "is required"
	} else if utf8.RuneCountInString(in.Name) > 100 {
		fe["name"] = "must be at most 100 characters"
	}
	in.Description = strings.TrimSpace(in.Description)
	if utf8.RuneCountInString(in.Description) > 1000 {
		fe["description"] = "must be at most 1000 characters"
	}
	in.Icon = strings.TrimSpace(in.Icon)
	if utf8.RuneCountInString(in.Icon) > 8 {
		fe["icon"] = "must be a single emoji or a short symbol (at most 8 characters)"
	}
	in.Color = strings.TrimSpace(in.Color)
	if in.Color != "" && !colorRE.MatchString(in.Color) {
		fe["color"] = "must be a hex color such as #2563eb or a color name"
	}
	if in.Fields == nil {
		in.Fields = []FieldDef{}
	}
	if len(in.Fields) > maxFieldsPerType {
		fe["fields"] = fmt.Sprintf("at most %d fields per type", maxFieldsPerType)
	}
	seen := map[string]FieldKind{}
	fields := make([]FieldDef, 0, len(in.Fields))
	for i, f := range in.Fields {
		at := fmt.Sprintf("fields[%d]", i)
		f.Key = strings.TrimSpace(f.Key)
		if !keyRE.MatchString(f.Key) {
			fe[at+".key"] = fmt.Sprintf("%q is not a valid field key: use 1-32 lowercase letters, digits or underscores, starting with a letter", f.Key)
			continue
		}
		at = "fields." + f.Key
		if _, dup := seen[f.Key]; dup {
			fe[at] = "duplicate field key"
			continue
		}
		f.Label = strings.TrimSpace(f.Label)
		if f.Label == "" {
			f.Label = humanize(f.Key)
		}
		if utf8.RuneCountInString(f.Label) > 100 {
			fe[at+".label"] = "must be at most 100 characters"
		}
		if !validKind(f.Kind) {
			fe[at+".kind"] = fmt.Sprintf("%q is not a field kind; use one of: %s", f.Kind, kindList())
			continue
		}
		seen[f.Key] = f.Kind
		switch f.Kind {
		case KindSelect, KindMultiSelect:
			opts, msg := normalizeOptions(f.Options)
			if msg != "" {
				fe[at+".options"] = msg
			}
			f.Options = opts
		default:
			if len(f.Options) > 0 {
				fe[at+".options"] = "options are only allowed on select and multiselect fields"
			}
			f.Options = nil
		}
		if f.Kind == KindMoney {
			f.Currency = strings.ToUpper(strings.TrimSpace(f.Currency))
			if f.Currency != "" && !currencyRE.MatchString(f.Currency) {
				fe[at+".currency"] = "must be a 3-letter ISO 4217 code such as EUR"
			}
		} else if f.Currency != "" {
			fe[at+".currency"] = "currency is only allowed on money fields"
			f.Currency = ""
		}
		fields = append(fields, f)
	}
	in.Fields = fields
	in.DateField = strings.TrimSpace(in.DateField)
	if in.DateField != "" {
		k, ok := seen[in.DateField]
		switch {
		case !ok:
			fe["date_field"] = fmt.Sprintf("%q is not a field of this type; define it in fields first", in.DateField)
		case k != KindDate && k != KindDateTime:
			fe["date_field"] = fmt.Sprintf("%q is a %s field; the date field must be a date or datetime field", in.DateField, k)
		}
	}
	if len(fe) > 0 {
		return in, NewValidation("invalid entry type", fe)
	}
	return in, nil
}

func normalizeOptions(opts []string) ([]string, string) {
	out := make([]string, 0, len(opts))
	seen := map[string]bool{}
	for _, o := range opts {
		o = strings.TrimSpace(o)
		if o == "" {
			continue
		}
		if utf8.RuneCountInString(o) > 100 {
			return nil, fmt.Sprintf("option %q is longer than 100 characters", o)
		}
		l := strings.ToLower(o)
		if seen[l] {
			return nil, fmt.Sprintf("duplicate option %q", o)
		}
		seen[l] = true
		out = append(out, o)
	}
	if len(out) == 0 {
		return nil, "select and multiselect fields need at least one option"
	}
	return out, ""
}

func humanize(key string) string {
	s := strings.ReplaceAll(key, "_", " ")
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

const typeCols = `t.id, t.collection_id, t.key, t.name, t.description, t.icon, t.color, t.date_field, t.fields,
	t.position, t.created_at, t.updated_at`

func scanType(row pgx.Row) (*EntryType, error) {
	t := &EntryType{}
	var raw []byte
	if err := row.Scan(&t.ID, &t.CollectionID, &t.Key, &t.Name, &t.Description, &t.Icon, &t.Color,
		&t.DateField, &raw, &t.Position, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &t.Fields); err != nil {
		return nil, fmt.Errorf("decode fields of type %s: %w", t.Key, err)
	}
	if t.Fields == nil {
		t.Fields = []FieldDef{}
	}
	return t, nil
}

func loadTypes(ctx context.Context, q querier, collectionID string) ([]EntryType, error) {
	rows, err := q.Query(ctx, `
		SELECT `+typeCols+`, (SELECT count(*) FROM entries e WHERE e.type_id = t.id)
		FROM entry_types t WHERE t.collection_id = $1 ORDER BY t.position, t.key`, collectionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []EntryType{}
	for rows.Next() {
		t := EntryType{}
		var raw []byte
		if err := rows.Scan(&t.ID, &t.CollectionID, &t.Key, &t.Name, &t.Description, &t.Icon, &t.Color,
			&t.DateField, &raw, &t.Position, &t.CreatedAt, &t.UpdatedAt, &t.EntryCount); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &t.Fields); err != nil {
			return nil, fmt.Errorf("decode fields of type %s: %w", t.Key, err)
		}
		if t.Fields == nil {
			t.Fields = []FieldDef{}
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func typeKeys(types []EntryType) string {
	keys := make([]string, len(types))
	for i, t := range types {
		keys[i] = t.Key
	}
	sort.Strings(keys)
	return strings.Join(keys, ", ")
}

func (t *EntryType) field(key string) (FieldDef, bool) {
	for _, f := range t.Fields {
		if f.Key == key {
			return f, true
		}
	}
	return FieldDef{}, false
}

// ListTypes returns the collection's entry types in display order, with the
// number of entries of each. Any member may call it.
func (s *Service) ListTypes(ctx context.Context, actor Actor, collectionID string) ([]EntryType, error) {
	if _, err := s.Authorize(ctx, actor, collectionID, RoleViewer); err != nil {
		return nil, err
	}
	return loadTypes(ctx, s.pool, collectionID)
}

// GetType returns one entry type by key. An unknown key is a NotFound error
// listing the collection's type keys.
func (s *Service) GetType(ctx context.Context, actor Actor, collectionID, key string) (*EntryType, error) {
	types, err := s.ListTypes(ctx, actor, collectionID)
	if err != nil {
		return nil, err
	}
	key = strings.ToLower(strings.TrimSpace(key))
	for i := range types {
		if types[i].Key == key {
			return &types[i], nil
		}
	}
	return nil, NewError(NotFound, "entry type %q not found; this collection's types are: %s", key, typeKeys(types))
}

// CreateType adds a new entry type (editor role). A key already used in the
// collection is a validation error.
func (s *Service) CreateType(ctx context.Context, actor Actor, collectionID string, in TypeInput) (*EntryType, error) {
	return s.writeType(ctx, actor, collectionID, in, false)
}

// SaveType creates the type or, when its key already exists, replaces its
// definition (editor role). Existing entries are never rewritten.
func (s *Service) SaveType(ctx context.Context, actor Actor, collectionID string, in TypeInput) (*EntryType, error) {
	return s.writeType(ctx, actor, collectionID, in, true)
}

func (s *Service) writeType(ctx context.Context, actor Actor, collectionID string, in TypeInput, upsert bool) (*EntryType, error) {
	if _, err := s.Authorize(ctx, actor, collectionID, RoleEditor); err != nil {
		return nil, err
	}
	in, err := normalizeType(in)
	if err != nil {
		return nil, err
	}
	fields, _ := json.Marshal(in.Fields)
	conflict := ""
	if upsert {
		conflict = ` ON CONFLICT (collection_id, key) DO UPDATE SET name = EXCLUDED.name, description = EXCLUDED.description,
			icon = EXCLUDED.icon, color = EXCLUDED.color, date_field = EXCLUDED.date_field, fields = EXCLUDED.fields, updated_at = now()`
	}
	var key string
	err = s.pool.QueryRow(ctx, `
		INSERT INTO entry_types (collection_id, key, name, description, icon, color, date_field, fields, position)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, (SELECT coalesce(max(position) + 1, 0) FROM entry_types WHERE collection_id = $1))`+
		conflict+` RETURNING key`,
		collectionID, in.Key, in.Name, in.Description, in.Icon, in.Color, in.DateField, fields).Scan(&key)
	if isUniqueViolation(err) {
		return nil, NewValidation(fmt.Sprintf("an entry type with key %q already exists in this collection", in.Key),
			map[string]string{"key": "already used; pick another key or use save_type to replace the existing definition"})
	}
	if err != nil {
		return nil, err
	}
	return s.GetType(ctx, actor, collectionID, key)
}

// UpdateType applies the non-nil changes to an existing type (editor role).
func (s *Service) UpdateType(ctx context.Context, actor Actor, collectionID, key string, up TypeUpdate) (*EntryType, error) {
	if _, err := s.Authorize(ctx, actor, collectionID, RoleEditor); err != nil {
		return nil, err
	}
	cur, err := s.GetType(ctx, actor, collectionID, key)
	if err != nil {
		return nil, err
	}
	in := TypeInput{Key: cur.Key, Name: cur.Name, Description: cur.Description, Icon: cur.Icon,
		Color: cur.Color, DateField: cur.DateField, Fields: cur.Fields}
	if up.Name != nil {
		in.Name = *up.Name
	}
	if up.Description != nil {
		in.Description = *up.Description
	}
	if up.Icon != nil {
		in.Icon = *up.Icon
	}
	if up.Color != nil {
		in.Color = *up.Color
	}
	if up.DateField != nil {
		in.DateField = *up.DateField
	}
	if up.Fields != nil {
		in.Fields = *up.Fields
	}
	in, err = normalizeType(in)
	if err != nil {
		return nil, err
	}
	fields, _ := json.Marshal(in.Fields)
	if _, err := s.pool.Exec(ctx, `
		UPDATE entry_types SET name = $2, description = $3, icon = $4, color = $5, date_field = $6, fields = $7, updated_at = now()
		WHERE id = $1`, cur.ID, in.Name, in.Description, in.Icon, in.Color, in.DateField, fields); err != nil {
		return nil, err
	}
	return s.GetType(ctx, actor, collectionID, cur.Key)
}

// DeleteType removes an entry type that has no entries (editor role). A type
// in use is refused with a Conflict error stating how many entries use it.
func (s *Service) DeleteType(ctx context.Context, actor Actor, collectionID, key string) error {
	if _, err := s.Authorize(ctx, actor, collectionID, RoleEditor); err != nil {
		return err
	}
	return s.inTx(ctx, func(tx pgx.Tx) error {
		var id string
		var n int
		err := tx.QueryRow(ctx, `SELECT id FROM entry_types WHERE collection_id = $1 AND key = $2 FOR UPDATE`,
			collectionID, strings.ToLower(strings.TrimSpace(key))).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			types, lerr := loadTypes(ctx, tx, collectionID)
			if lerr != nil {
				return lerr
			}
			return NewError(NotFound, "entry type %q not found; this collection's types are: %s", key, typeKeys(types))
		}
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM entries WHERE type_id = $1`, id).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return NewError(Conflict, "entry type %q is used by %d entries and cannot be deleted; move or delete those entries first", key, n)
		}
		_, err = tx.Exec(ctx, `DELETE FROM entry_types WHERE id = $1`, id)
		return err
	})
}
