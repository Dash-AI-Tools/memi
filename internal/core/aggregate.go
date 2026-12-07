package core

import (
	"context"
	"fmt"
	"strings"
)

// Aggregate operations.
const (
	OpCount = "count"
	OpSum   = "sum"
	OpAvg   = "avg"
	OpMin   = "min"
	OpMax   = "max"
)

var aggOps = []string{OpCount, OpSum, OpAvg, OpMin, OpMax}

// AggregateRequest is a Filter plus what to compute. Field is required for
// sum/avg/min/max and must be a number or money field. GroupBy is one of
// type, tag, author, day, week, month or a field key.
type AggregateRequest struct {
	Filter
	Op      string `json:"op,omitempty"` // default count
	Field   string `json:"field,omitempty"`
	GroupBy string `json:"group_by,omitempty"`
}

// AggregateGroup is one row of a grouped aggregate. Count is the number of
// entries that contributed to Value.
type AggregateGroup struct {
	Key   string  `json:"key"`
	Label string  `json:"label"`
	Value float64 `json:"value"`
	Count int     `json:"count"`
}

// AggregateResult is the overall value over all matching entries plus, when
// grouped, one row per group. Entries without a numeric value for Field are
// ignored by sum/avg/min/max. Grouping by tag or a multiselect field counts an
// entry in each of its groups, so group values can add up to more than Total.
// Currency is set when Field is a money field.
type AggregateResult struct {
	Op       string           `json:"op"`
	Field    string           `json:"field,omitempty"`
	GroupBy  string           `json:"group_by,omitempty"`
	Total    float64          `json:"total"`
	Count    int              `json:"count"`
	Groups   []AggregateGroup `json:"groups"`
	Currency string           `json:"currency,omitempty"`
}

var timeGroups = map[string]string{"day": "YYYY-MM-DD", "week": "YYYY-MM-DD", "month": "YYYY-MM"}

// Aggregate computes count/sum/avg/min/max over the entries matching the
// filter, optionally grouped.
func (s *Service) Aggregate(ctx context.Context, actor Actor, req AggregateRequest) (*AggregateResult, error) {
	col, err := s.ResolveCollection(ctx, actor, req.Collection)
	if err != nil {
		return nil, err
	}
	ev, err := s.newEnv(ctx, actor, col)
	if err != nil {
		return nil, err
	}
	return ev.aggregate(ctx, req)
}

// numericField returns the definition of a sum/avg/min/max field and its
// currency (for money fields).
func (p *plan) numericField(key string) (FieldDef, string, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return FieldDef{}, "", invalid("field", "field is required for sum, avg, min and max; numeric fields here: %s", p.numericFields())
	}
	def, err := p.fieldDef(key)
	if err != nil {
		return FieldDef{}, "", err
	}
	cur := ""
	for _, t := range p.types {
		f, ok := t.field(key)
		if !ok {
			continue
		}
		if categoryOf(f.Kind) != catNumber {
			return FieldDef{}, "", invalid("field", "field %q is not numeric (it is %s in type %q); sum, avg, min and max need a number or money field. Numeric fields here: %s",
				key, f.Kind, t.Key, p.numericFields())
		}
		if f.Kind == KindMoney {
			c := f.Currency
			if c == "" {
				c = p.ev.col.Currency
			}
			if cur == "" {
				cur = c
			} else if cur != c {
				cur = ""
			}
		}
	}
	return def, cur, nil
}

func (p *plan) numericFields() string {
	set := map[string]bool{}
	var keys []string
	for _, t := range p.types {
		for _, f := range t.Fields {
			if categoryOf(f.Kind) == catNumber && !set[f.Key] {
				set[f.Key] = true
				keys = append(keys, f.Key)
			}
		}
	}
	if len(keys) == 0 {
		return "(none)"
	}
	return strings.Join(keys, ", ")
}

func (ev *env) aggregate(ctx context.Context, req AggregateRequest) (*AggregateResult, error) {
	req.Sort = ""
	p, err := ev.compile(ctx, req.Filter)
	if err != nil {
		return nil, err
	}
	op := strings.ToLower(strings.TrimSpace(req.Op))
	if op == "" {
		op = OpCount
	}
	valid := false
	for _, o := range aggOps {
		valid = valid || o == op
	}
	if !valid {
		return nil, invalid("op", "unknown op %q; use one of: %s", req.Op, strings.Join(aggOps, ", "))
	}
	res := &AggregateResult{Op: op, Groups: []AggregateGroup{}}

	// value and count expressions
	conds := p.where()
	valueSQL, countSQL := "count(*)::float8", "count(*)"
	if op != OpCount {
		def, cur, err := p.numericField(req.Field)
		if err != nil {
			return nil, err
		}
		res.Field, res.Currency = def.Key, cur
		n := fmt.Sprintf(sqlNumber, p.b.add(def.Key)+"::text")
		conds += " AND " + n + " IS NOT NULL"
		valueSQL = "coalesce(" + op + "(" + n + "), 0)::float8"
		countSQL = "count(*)"
	}

	if err := ev.s.pool.QueryRow(ctx, "SELECT "+valueSQL+", "+countSQL+" FROM entries e WHERE "+conds, p.b.args...).
		Scan(&res.Total, &res.Count); err != nil {
		return nil, err
	}
	gb := strings.TrimSpace(req.GroupBy)
	if gb == "" {
		return res, nil
	}
	res.GroupBy = gb

	joins, keySQL, labelSQL, chrono, err := p.groupExprs(gb)
	if err != nil {
		return nil, err
	}
	order := "3 DESC, 2, 1"
	if chrono {
		order = "1"
	}
	rows, err := ev.s.pool.Query(ctx, "SELECT "+keySQL+", "+labelSQL+", "+valueSQL+", "+countSQL+
		" FROM entries e JOIN entry_types t ON t.id = e.type_id "+joins+" WHERE "+conds+" GROUP BY 1, 2 ORDER BY "+order, p.b.args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var g AggregateGroup
		if err := rows.Scan(&g.Key, &g.Label, &g.Value, &g.Count); err != nil {
			return nil, err
		}
		res.Groups = append(res.Groups, g)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return res, p.labelGroups(ctx, gb, res.Groups)
}

// groupExprs returns the extra joins and key/label SQL for a group-by.
func (p *plan) groupExprs(gb string) (joins, key, label string, chrono bool, err error) {
	switch gb {
	case "type":
		return "", "t.key", "t.name", false, nil
	case "tag":
		return "LEFT JOIN LATERAL unnest(e.tags) AS tg(tag) ON true", "coalesce(tg.tag, '')", "coalesce(tg.tag, '')", false, nil
	case "author":
		return "LEFT JOIN users au ON au.id = e.created_by", "coalesce(e.created_by::text, '')", "coalesce(au.name, '')", false, nil
	case "day", "week", "month":
		tz := p.b.add(p.ev.col.Timezone) + "::text"
		k := fmt.Sprintf("to_char(date_trunc('%s', e.at AT TIME ZONE %s), '%s')", gb, tz, timeGroups[gb])
		return "", k, k, true, nil
	}
	if !keyRE.MatchString(gb) {
		return "", "", "", false, invalid("group_by", "group_by %q is not valid; use type, tag, author, day, week, month or a field key (%s)", gb, p.fieldList())
	}
	def, ferr := p.fieldDef(gb)
	if ferr != nil {
		return "", "", "", false, invalid("group_by", "unknown group_by %q; use type, tag, author, day, week, month or a field key (%s)", gb, p.fieldList())
	}
	k := p.b.add(def.Key) + "::text"
	switch def.Kind {
	case KindText, KindSelect, KindBoolean, KindPerson, KindURL, KindDate:
		x := "coalesce(e.data ->> " + k + ", '')"
		return "", x, x, false, nil
	case KindMultiSelect:
		j := "LEFT JOIN LATERAL jsonb_array_elements_text(CASE WHEN jsonb_typeof(e.data -> " + k + ") = 'array' THEN e.data -> " + k + " ELSE '[]'::jsonb END) AS ms(v) ON true"
		return j, "coalesce(ms.v, '')", "coalesce(ms.v, '')", false, nil
	}
	return "", "", "", false, invalid("group_by", "cannot group by %s field %q; group by a select, person, boolean, text or date field, or by type, tag, author, day, week, month", def.Kind, gb)
}

// labelGroups fills human labels: names for people, placeholders for empty keys.
func (p *plan) labelGroups(ctx context.Context, gb string, groups []AggregateGroup) error {
	person := false
	if def, err := p.fieldDef(gb); err == nil && def.Kind == KindPerson {
		person = true
	}
	var ids []string
	for _, g := range groups {
		if person && ValidUUID(g.Key) {
			ids = append(ids, g.Key)
		}
	}
	names := map[string]string{}
	if len(ids) > 0 {
		rows, err := p.ev.s.pool.Query(ctx, `SELECT id::text, name FROM users WHERE id = ANY($1::uuid[])`, ids)
		if err != nil {
			return err
		}
		defer rows.Close()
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
	}
	empty := map[string]string{"tag": "(no tag)", "author": "(unknown)"}
	for i := range groups {
		g := &groups[i]
		if n, ok := names[g.Key]; ok {
			g.Label = n
		}
		if g.Label == "" {
			if e, ok := empty[gb]; ok {
				g.Label = e
			} else {
				g.Label = "(none)"
			}
		}
	}
	return nil
}
