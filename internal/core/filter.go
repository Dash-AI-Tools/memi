package core

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Sort orders accepted in Filter.Sort.
const (
	SortDateDesc    = "date_desc"
	SortDateAsc     = "date_asc"
	SortCreatedDesc = "created_desc"
	SortUpdatedDesc = "updated_desc"
	SortRelevance   = "relevance"
)

const (
	defaultLimit = 20
	maxLimit     = 200
)

var whereOps = []string{"eq", "neq", "gt", "gte", "lt", "lte", "contains", "exists", "not_exists"}

// SearchResult is a page of matching entries and the total number of matches.
type SearchResult struct {
	Entries []Entry `json:"entries"`
	Total   int     `json:"total"`
}

// sqlArgs accumulates positional parameters.
type sqlArgs struct{ args []any }

func (b *sqlArgs) add(v any) string {
	b.args = append(b.args, v)
	return "$" + strconv.Itoa(len(b.args))
}

// plan is a compiled filter: WHERE conditions over `entries e` with their
// positional arguments, plus ordering and paging.
type plan struct {
	ev     *env
	b      sqlArgs
	conds  []string
	types  []*EntryType // the types the filter applies to (all when none named)
	order  string
	limit  int
	offset int
}

func (p *plan) where() string { return strings.Join(p.conds, " AND ") }

func invalid(field, format string, args ...any) *Error {
	msg := fmt.Sprintf(format, args...)
	return NewValidation(msg, map[string]string{field: msg})
}

// compile validates a filter against the collection and turns it into SQL
// conditions. All values are bound as parameters.
func (ev *env) compile(ctx context.Context, f Filter) (*plan, error) {
	p := &plan{ev: ev}
	p.conds = append(p.conds, "e.collection_id = "+p.b.add(ev.col.ID))

	// types
	if len(f.Types) > 0 {
		seen := map[string]bool{}
		var ids []string
		for _, k := range f.Types {
			t, err := ev.typeByKey(k)
			if err != nil {
				e := err.(*Error)
				return nil, invalid("types", "%s", strings.Replace(e.Message, "an entry type is required; ", "", 1))
			}
			if !seen[t.Key] {
				seen[t.Key] = true
				ids = append(ids, t.ID)
				p.types = append(p.types, t)
			}
		}
		p.conds = append(p.conds, "e.type_id = ANY("+p.b.add(ids)+"::uuid[])")
	} else {
		for i := range ev.types {
			p.types = append(p.types, &ev.types[i])
		}
	}

	// tags
	if len(f.Tags) > 0 {
		tags, err := normalizeTags(f.Tags)
		if err != nil {
			return nil, err
		}
		if len(tags) > 0 {
			p.conds = append(p.conds, "e.tags @> "+p.b.add(tags)+"::text[]")
		}
	}

	// text query
	rank := ""
	for _, q := range append([]string{f.Query}, f.andQueries...) {
		q = strings.TrimSpace(q)
		if q == "" {
			continue
		}
		a := p.b.add(q)
		p.conds = append(p.conds, "e.search @@ websearch_to_tsquery('simple', "+a+")")
		if rank == "" {
			rank = "ts_rank(e.search, websearch_to_tsquery('simple', " + a + "))"
		}
	}

	// author
	if a := strings.TrimSpace(f.Author); a != "" {
		id, msg := ev.resolveMember(ctx, a, true)
		if msg != "" {
			return nil, invalid("author", "%s", msg)
		}
		p.conds = append(p.conds, "e.created_by = "+p.b.add(id)+"::uuid")
	}

	// assignee
	if a := strings.TrimSpace(f.Assignee); a != "" {
		cond, err := p.assigneeCond(ctx, a)
		if err != nil {
			return nil, err
		}
		p.conds = append(p.conds, cond)
	}

	// primary date range
	if err := p.addRange(f); err != nil {
		return nil, err
	}

	// field conditions
	for i, w := range f.Where {
		cond, err := p.compileWhere(ctx, w)
		if err != nil {
			e := err.(*Error)
			return nil, NewValidation(fmt.Sprintf("where[%d]: %s", i, e.Message), map[string]string{fmt.Sprintf("where[%d]", i): e.Message})
		}
		p.conds = append(p.conds, cond)
	}

	// sort and paging
	switch strings.TrimSpace(f.Sort) {
	case "", SortDateDesc:
		p.order = "e.at DESC, e.id"
	case SortDateAsc:
		p.order = "e.at ASC, e.id"
	case SortCreatedDesc:
		p.order = "e.created_at DESC, e.id"
	case SortUpdatedDesc:
		p.order = "e.updated_at DESC, e.id"
	case SortRelevance:
		if rank == "" {
			return nil, invalid("sort", "sort \"relevance\" needs a text query; add query or use date_desc, date_asc, created_desc or updated_desc")
		}
		p.order = rank + " DESC, e.at DESC, e.id"
	default:
		return nil, invalid("sort", "unknown sort %q; use one of: date_desc, date_asc, created_desc, updated_desc, relevance", f.Sort)
	}
	p.limit = f.Limit
	if p.limit <= 0 {
		p.limit = defaultLimit
	}
	if p.limit > maxLimit {
		p.limit = maxLimit
	}
	if p.offset = f.Offset; p.offset < 0 {
		p.offset = 0
	}
	return p, nil
}

func (p *plan) addRange(f Filter) error {
	var r timeRange
	rng := strings.ToLower(strings.TrimSpace(f.Range))
	if rng != "" {
		if strings.TrimSpace(f.From) != "" || strings.TrimSpace(f.To) != "" {
			return invalid("range", "use either range (%s) or from/to, not both", strings.Join(RelativeRanges, ", "))
		}
		var err error
		if r, err = relativeRange(rng, p.ev.now, p.ev.loc); err != nil {
			return invalid("range", "%s", err.Error())
		}
	} else {
		var fe map[string]string
		if r, fe = absoluteRange(f.From, f.To, p.ev.loc); len(fe) > 0 {
			return NewValidation("invalid date range", fe)
		}
		if r.from != nil && r.to != nil && !r.from.Before(*r.to) {
			return invalid("to", "to must not be before from")
		}
	}
	if r.from != nil {
		p.conds = append(p.conds, "e.at >= "+p.b.add(*r.from))
	}
	if r.to != nil {
		p.conds = append(p.conds, "e.at < "+p.b.add(*r.to))
	}
	return nil
}

// category groups field kinds that compare the same way.
type category int

const (
	catText category = iota
	catNumber
	catBool
	catDate
	catDateTime
	catMulti
	catPerson
)

func categoryOf(k FieldKind) category {
	switch k {
	case KindNumber, KindMoney:
		return catNumber
	case KindBoolean:
		return catBool
	case KindDate:
		return catDate
	case KindDateTime:
		return catDateTime
	case KindMultiSelect:
		return catMulti
	case KindPerson:
		return catPerson
	}
	return catText
}

// fieldDef finds the definition of a field key among the plan's types. A key
// must match the key pattern and exist in at least one type; if several types
// define it, they must agree on how it compares.
func (p *plan) fieldDef(key string) (FieldDef, error) {
	if !keyRE.MatchString(key) {
		return FieldDef{}, invalid("field", "%q is not a valid field key (lowercase letters, digits, underscore)", key)
	}
	var def FieldDef
	found := false
	for _, t := range p.types {
		f, ok := t.field(key)
		if !ok {
			continue
		}
		if found && categoryOf(f.Kind) != categoryOf(def.Kind) {
			return FieldDef{}, invalid("field", "field %q has different kinds in the selected types (%s vs %s); narrow the filter to one type", key, def.Kind, f.Kind)
		}
		if !found {
			def, found = f, true
		}
	}
	if !found {
		return FieldDef{}, invalid("field", "unknown field %q; valid fields: %s", key, p.fieldList())
	}
	return def, nil
}

func (p *plan) fieldList() string {
	set := map[string]bool{}
	for _, t := range p.types {
		for _, f := range t.Fields {
			set[f.Key] = true
		}
	}
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) == 0 {
		return "(none)"
	}
	return strings.Join(keys, ", ")
}

// escapeLike escapes LIKE wildcards in user text.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

const (
	sqlNumber = `(CASE WHEN jsonb_typeof(e.data -> %[1]s) = 'number' THEN (e.data ->> %[1]s)::numeric END)`
	sqlDT     = `(CASE WHEN jsonb_typeof(e.data -> %[1]s) = 'string' AND (e.data ->> %[1]s) ~ '^\d{4}-\d{2}-\d{2}T' THEN (e.data ->> %[1]s)::timestamptz END)`
)

func (p *plan) compileWhere(ctx context.Context, w Where) (string, error) {
	op := strings.ToLower(strings.TrimSpace(w.Op))
	def, err := p.fieldDef(strings.TrimSpace(w.Field))
	if err != nil {
		return "", err
	}
	k := p.b.add(def.Key) + "::text"
	switch op {
	case "exists":
		return fmt.Sprintf("coalesce(jsonb_typeof(e.data -> %s), 'null') <> 'null'", k), nil
	case "not_exists":
		return fmt.Sprintf("coalesce(jsonb_typeof(e.data -> %s), 'null') = 'null'", k), nil
	case "eq", "neq", "gt", "gte", "lt", "lte", "contains":
	default:
		return "", invalid("op", "unknown operator %q; use one of: %s", w.Op, strings.Join(whereOps, ", "))
	}
	if w.Value == nil {
		return "", invalid("value", "operator %q on field %q needs a value", op, def.Key)
	}
	cmp := map[string]string{"eq": "=", "gt": ">", "gte": ">=", "lt": "<", "lte": "<="}
	neq := op == "neq"
	ordered := op == "gt" || op == "gte" || op == "lt" || op == "lte"
	// compare builds `expr <op> param`, using IS DISTINCT FROM for neq so
	// entries without a value count as "not equal".
	compare := func(expr string, v any, cast string) string {
		a := p.b.add(v) + cast
		if neq {
			return expr + " IS DISTINCT FROM " + a
		}
		return expr + " " + cmp[op] + " " + a
	}
	cat := categoryOf(def.Kind)
	if op == "contains" && cat != catText && cat != catMulti {
		return "", invalid("op", "operator \"contains\" works on text, select, url and multiselect fields; %q is %s", def.Key, def.Kind)
	}
	if ordered && cat != catNumber && cat != catDate && cat != catDateTime {
		return "", invalid("op", "operator %q works on number, money, date and datetime fields; %q is %s", op, def.Key, def.Kind)
	}
	bad := func(want string) error {
		return invalid("value", "value %v for field %q must be %s", w.Value, def.Key, want)
	}
	switch cat {
	case catNumber:
		n, ok := toFloat(w.Value)
		if !ok {
			return "", bad("a number")
		}
		return compare(fmt.Sprintf(sqlNumber, k), n, "::numeric"), nil
	case catBool:
		b, ok := toBool(w.Value)
		if !ok {
			return "", bad("true or false")
		}
		return compare("(e.data -> "+k+")", strconv.FormatBool(b), "::jsonb"), nil
	case catDate:
		s, _ := str(w.Value)
		d, err := time.Parse(dateLayout, s)
		if err != nil {
			return "", bad("a date in YYYY-MM-DD format")
		}
		return compare("(e.data ->> "+k+")", d.Format(dateLayout), ""), nil
	case catDateTime:
		s, _ := str(w.Value)
		t, ok := parseDateTime(s, p.ev.loc)
		if !ok {
			return "", bad("an RFC 3339 datetime or YYYY-MM-DD date")
		}
		return compare(fmt.Sprintf(sqlDT, k), t, "::timestamptz"), nil
	case catPerson:
		s, _ := str(w.Value)
		id, msg := p.ev.resolveMember(ctx, s, true)
		if msg != "" {
			return "", invalid("value", "%s", msg)
		}
		return compare("(e.data ->> "+k+")", id, ""), nil
	case catMulti:
		s, ok := str(w.Value)
		if !ok {
			return "", bad("one option")
		}
		if o, ok := matchOption(def.Options, s); ok {
			s = o
		}
		in := "coalesce((e.data -> " + k + ") @> jsonb_build_array(" + p.b.add(s) + "::text), false)"
		if neq {
			return "NOT " + in, nil
		}
		return in, nil
	}
	s, ok := str(w.Value)
	if !ok {
		return "", bad("text")
	}
	if op == "contains" {
		return "(e.data ->> " + k + ") ILIKE " + p.b.add("%"+escapeLike(s)+"%") + ` ESCAPE '\'`, nil
	}
	a := p.b.add(s)
	if neq {
		return "lower(e.data ->> " + k + ") IS DISTINCT FROM lower(" + a + ")", nil
	}
	return "lower(e.data ->> " + k + ") = lower(" + a + ")", nil
}

// Search returns the entries matching the filter, with the total count. The
// filter's Collection follows the default collection resolution rules.
func (s *Service) Search(ctx context.Context, actor Actor, f Filter) (*SearchResult, error) {
	col, err := s.ResolveCollection(ctx, actor, f.Collection)
	if err != nil {
		return nil, err
	}
	ev, err := s.newEnv(ctx, actor, col)
	if err != nil {
		return nil, err
	}
	return ev.search(ctx, f)
}

func (ev *env) search(ctx context.Context, f Filter) (*SearchResult, error) {
	p, err := ev.compile(ctx, f)
	if err != nil {
		return nil, err
	}
	res := &SearchResult{}
	if err := ev.s.pool.QueryRow(ctx, "SELECT count(*) FROM entries e WHERE "+p.where(), p.b.args...).Scan(&res.Total); err != nil {
		return nil, err
	}
	args := append([]any{}, p.b.args...)
	args = append(args, p.limit, p.offset)
	n := len(args)
	res.Entries, err = collectEntries(ctx, ev.s.pool, entrySelect+" WHERE "+p.where()+" ORDER BY "+p.order+
		" LIMIT $"+strconv.Itoa(n-1)+" OFFSET $"+strconv.Itoa(n), args...)
	return res, err
}
