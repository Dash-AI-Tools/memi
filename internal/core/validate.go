package core

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// env bundles what entry validation and querying need about one collection:
// its types, timezone, clock and (lazily loaded) members.
type env struct {
	s      *Service
	actor  Actor
	col    *Collection
	types  []EntryType
	loc    *time.Location
	now    time.Time
	member []Member
	loaded bool

	agentList    []Agent
	agentsLoaded bool
}

func (s *Service) newEnv(ctx context.Context, actor Actor, col *Collection) (*env, error) {
	types, err := loadTypes(ctx, s.pool, col.ID)
	if err != nil {
		return nil, err
	}
	return &env{s: s, actor: actor, col: col, types: types, loc: col.Location(), now: s.clock()}, nil
}

func (e *env) members(ctx context.Context) ([]Member, error) {
	if e.loaded {
		return e.member, nil
	}
	rows, err := e.s.pool.Query(ctx, `
		SELECT u.id, u.name, u.email, m.role, m.joined_at
		FROM collection_members m JOIN users u ON u.id = m.user_id
		WHERE m.collection_id = $1 ORDER BY m.joined_at, u.id`, e.col.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.UserID, &m.Name, &m.Email, &m.Role, &m.JoinedAt); err != nil {
			return nil, err
		}
		e.member = append(e.member, m)
	}
	e.loaded = true
	return e.member, rows.Err()
}

func (e *env) typeByKey(key string) (*EntryType, error) {
	k := strings.ToLower(strings.TrimSpace(key))
	for i := range e.types {
		if e.types[i].Key == k {
			return &e.types[i], nil
		}
	}
	if k == "" {
		return nil, NewValidation("an entry type is required; this collection's types are: "+typeKeys(e.types),
			map[string]string{"type": "is required"})
	}
	return nil, NewValidation(fmt.Sprintf("unknown entry type %q; this collection's types are: %s", key, typeKeys(e.types)),
		map[string]string{"type": "unknown type; valid keys: " + typeKeys(e.types)})
}

// resolveMember maps a person reference (user id, email, display name or
// "me") to a member's user id. With anyUUID a well-formed user id is accepted
// even when that user is no longer a member (to find a former member's work).
func (e *env) resolveMember(ctx context.Context, ref string, anyUUID bool) (string, string) {
	ref = strings.TrimSpace(ref)
	if strings.EqualFold(ref, "me") {
		return e.actor.UserID, ""
	}
	ms, err := e.members(ctx)
	if err != nil {
		return "", err.Error()
	}
	if ValidUUID(ref) {
		for _, m := range ms {
			if strings.EqualFold(m.UserID, ref) {
				return m.UserID, ""
			}
		}
		if anyUUID {
			return strings.ToLower(ref), ""
		}
	}
	var hits []Member
	for _, m := range ms {
		if strings.Contains(ref, "@") {
			if strings.EqualFold(m.Email, ref) {
				hits = append(hits, m)
			}
		} else if strings.EqualFold(m.Name, ref) {
			hits = append(hits, m)
		}
	}
	switch len(hits) {
	case 1:
		return hits[0].UserID, ""
	case 0:
		names := make([]string, len(ms))
		for i, m := range ms {
			names[i] = fmt.Sprintf("%s <%s>", m.Name, m.Email)
		}
		return "", fmt.Sprintf("no member of this collection matches %q; use \"me\", an email, a name or a user id. Members: %s", ref, strings.Join(names, ", "))
	}
	emails := make([]string, len(hits))
	for i, m := range hits {
		emails[i] = m.Email
	}
	return "", fmt.Sprintf("%q matches several members; use one of these emails: %s", ref, strings.Join(emails, ", "))
}

var numberRE = regexp.MustCompile(`^[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?$`)

// toFloat converts JSON numbers and numeric strings to float64.
func toFloat(v any) (float64, bool) {
	var f float64
	switch x := v.(type) {
	case float64:
		f = x
	case float32:
		f = float64(x)
	case int:
		f = float64(x)
	case int32:
		f = float64(x)
	case int64:
		f = float64(x)
	case interface{ Float64() (float64, error) }: // json.Number
		var err error
		if f, err = x.Float64(); err != nil {
			return 0, false
		}
	case string:
		s := strings.TrimSpace(x)
		if !numberRE.MatchString(s) {
			return 0, false
		}
		var err error
		if f, err = strconv.ParseFloat(s, 64); err != nil {
			return 0, false
		}
	default:
		return 0, false
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

func toBool(v any) (bool, bool) {
	switch x := v.(type) {
	case bool:
		return x, true
	case string:
		switch strings.ToLower(strings.TrimSpace(x)) {
		case "true", "yes", "y", "1":
			return true, true
		case "false", "no", "n", "0":
			return false, true
		}
	}
	return false, false
}

const dateLayout = "2006-01-02"

var dateTimeLayouts = []string{"2006-01-02T15:04:05.999999999", "2006-01-02T15:04", "2006-01-02 15:04:05.999999999", "2006-01-02 15:04"}

// parseDateTime parses RFC 3339 (with offset or Z) or an offset-less datetime
// in loc. A bare date means midnight in loc.
func parseDateTime(s string, loc *time.Location) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true
	}
	for _, l := range dateTimeLayouts {
		if t, err := time.ParseInLocation(l, s, loc); err == nil {
			return t, true
		}
	}
	if t, err := time.ParseInLocation(dateLayout, s, loc); err == nil {
		return t, true
	}
	return time.Time{}, false
}

func str(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x), true
	case bool, float64, int, int64, float32, int32:
		return strings.TrimSpace(fmt.Sprint(x)), true
	}
	return "", false
}

func isEmptyValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	case []string:
		return len(x) == 0
	}
	return false
}

// matchOption returns the canonical option equal (case-insensitively) to v.
func matchOption(opts []string, v string) (string, bool) {
	for _, o := range opts {
		if strings.EqualFold(o, v) {
			return o, true
		}
	}
	return "", false
}

// coerce validates one value against its field definition and returns the
// value to store. A non-empty message describes why the value was rejected.
func (e *env) coerce(ctx context.Context, f FieldDef, v any) (any, string) {
	switch f.Kind {
	case KindText, KindLongText:
		s, ok := str(v)
		if !ok {
			return nil, "must be text"
		}
		limit := 1000
		if f.Kind == KindLongText {
			limit = 100000
		}
		if utf8.RuneCountInString(s) > limit {
			return nil, fmt.Sprintf("must be at most %d characters", limit)
		}
		return s, ""
	case KindNumber, KindMoney:
		n, ok := toFloat(v)
		if !ok {
			return nil, fmt.Sprintf("must be a number (got %v); send 42.5 or \"42.5\", without currency symbols or thousands separators", v)
		}
		return n, ""
	case KindDate:
		s, ok := str(v)
		if !ok {
			return nil, "must be a date in YYYY-MM-DD format"
		}
		t, err := time.Parse(dateLayout, s)
		if err != nil {
			return nil, fmt.Sprintf("%q is not a date; use YYYY-MM-DD, for example 2026-12-05", s)
		}
		return t.Format(dateLayout), ""
	case KindDateTime:
		s, ok := str(v)
		if !ok {
			return nil, "must be a datetime in RFC 3339 format"
		}
		t, ok := parseDateTime(s, e.loc)
		if !ok {
			return nil, fmt.Sprintf("%q is not a datetime; use RFC 3339 such as 2026-12-05T18:30:00+01:00, or 2026-12-05T18:30 for the collection timezone (%s)", s, e.col.Timezone)
		}
		return t.In(e.loc).Format(time.RFC3339), ""
	case KindBoolean:
		b, ok := toBool(v)
		if !ok {
			return nil, "must be true or false"
		}
		return b, ""
	case KindSelect:
		s, ok := str(v)
		if !ok {
			return nil, "must be one of: " + strings.Join(f.Options, ", ")
		}
		o, ok := matchOption(f.Options, s)
		if !ok {
			return nil, fmt.Sprintf("%q is not allowed; choose one of: %s", s, strings.Join(f.Options, ", "))
		}
		return o, ""
	case KindMultiSelect:
		var items []string
		switch x := v.(type) {
		case []any:
			for _, it := range x {
				s, ok := str(it)
				if !ok {
					return nil, "must be a list of options from: " + strings.Join(f.Options, ", ")
				}
				items = append(items, s)
			}
		case []string:
			items = x
		case string:
			for _, p := range strings.Split(x, ",") {
				items = append(items, strings.TrimSpace(p))
			}
		default:
			return nil, "must be a list of options from: " + strings.Join(f.Options, ", ")
		}
		out := []string{}
		seen := map[string]bool{}
		for _, it := range items {
			if it == "" {
				continue
			}
			o, ok := matchOption(f.Options, it)
			if !ok {
				return nil, fmt.Sprintf("%q is not allowed; choose from: %s", it, strings.Join(f.Options, ", "))
			}
			if !seen[o] {
				seen[o] = true
				out = append(out, o)
			}
		}
		if len(out) == 0 {
			return nil, ""
		}
		return out, ""
	case KindPerson:
		s, ok := str(v)
		if !ok {
			return nil, "must be \"me\", a member's email, display name or user id"
		}
		id, msg := e.resolveMember(ctx, s, false)
		if msg != "" {
			return nil, msg
		}
		return id, ""
	case KindURL:
		s, ok := str(v)
		if !ok {
			return nil, "must be a URL"
		}
		u, err := url.Parse(s)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(s) > 2048 {
			return nil, fmt.Sprintf("%q is not a valid http(s) URL", s)
		}
		return s, ""
	}
	return nil, "unsupported field kind " + string(f.Kind)
}

func fieldKeys(t *EntryType) string {
	keys := make([]string, len(t.Fields))
	for i, f := range t.Fields {
		keys[i] = f.Key
	}
	if len(keys) == 0 {
		return "(none: this type has no fields)"
	}
	return strings.Join(keys, ", ")
}

// validateData merges input over existing stored data (nil on create) and
// validates the result against the type. A nil or empty value clears a field.
// Unknown keys are rejected unless they already exist in stored data (values
// of removed fields are retained untouched).
func (e *env) validateData(ctx context.Context, t *EntryType, existing, input map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(existing)+len(input))
	for k, v := range existing {
		out[k] = v
	}
	fe := map[string]string{}
	keys := make([]string, 0, len(input))
	for k := range input {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		f, ok := t.field(k)
		if !ok {
			if _, retained := existing[k]; !retained {
				fe[k] = fmt.Sprintf("unknown field for type %q; valid fields: %s", t.Key, fieldKeys(t))
			}
			continue
		}
		v := input[k]
		if isEmptyValue(v) {
			delete(out, k)
			continue
		}
		cv, msg := e.coerce(ctx, f, v)
		if msg != "" {
			fe[k] = msg
			continue
		}
		if cv == nil {
			delete(out, k)
			continue
		}
		out[k] = cv
	}
	for _, f := range t.Fields {
		if !f.Required {
			continue
		}
		if _, bad := fe[f.Key]; bad {
			continue
		}
		if _, ok := out[f.Key]; !ok {
			fe[f.Key] = "is required"
		}
	}
	if len(fe) > 0 {
		return nil, NewValidation(fmt.Sprintf("invalid data for entry type %q", t.Key), fe)
	}
	return out, nil
}

// primaryDate derives the entry's primary date from the type's date field.
func (e *env) primaryDate(t *EntryType, data map[string]any) (time.Time, bool) {
	if t.DateField == "" {
		return time.Time{}, false
	}
	s, ok := data[t.DateField].(string)
	if !ok || s == "" {
		return time.Time{}, false
	}
	f, ok := t.field(t.DateField)
	if !ok {
		return time.Time{}, false
	}
	if f.Kind == KindDate {
		d, err := time.ParseInLocation(dateLayout, s, e.loc)
		return d, err == nil
	}
	return parseDateTime(s, e.loc)
}
