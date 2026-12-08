package core

import (
	"reflect"
	"strings"
	"testing"
)

func (f *fixture) agg(actor Actor, req AggregateRequest) *AggregateResult {
	f.t.Helper()
	req.Collection = f.casa.ID
	r, err := f.s.Aggregate(f.ctx, actor, req)
	if err != nil {
		f.t.Fatalf("aggregate %+v: %v", req, err)
	}
	return r
}

func groupsOf(r *AggregateResult) [][2]any {
	out := [][2]any{}
	for _, g := range r.Groups {
		out = append(out, [2]any{g.Key, g.Value})
	}
	return out
}

func TestMonthlySpendByCategory(t *testing.T) {
	f := newFixture(t)
	f.at("2026-12-09 12:00")
	exp := func(actor Actor, title string, amount any, cat, day string, tags ...string) {
		d := map[string]any{"amount": amount, "spent_on": day}
		if cat != "" {
			d["category"] = cat
		}
		f.add(actor, CreateEntryInput{Type: "expense", Title: title, Data: d, Tags: tags})
	}
	exp(f.ana, "a", 82.4, "groceries", "2026-12-05", "weekly")
	exp(f.luis, "b", "17.6", "groceries", "2026-12-06", "weekly", "kids")
	exp(f.ana, "c", 150, "housing", "2026-12-01")
	exp(f.luis, "d", 40, "dining", "2026-12-08", "kids")
	exp(f.ana, "e", 12, "", "2026-12-08")
	exp(f.ana, "old", 999, "travel", "2026-11-20")
	f.add(f.ana, CreateEntryInput{Type: "note", Title: "not an expense"})

	r := f.agg(f.ana, AggregateRequest{Filter: Filter{Types: []string{"expense"}, Range: "this_month"}, Op: "sum", Field: "amount", GroupBy: "category"})
	want := [][2]any{{"housing", 150.0}, {"groceries", 100.0}, {"dining", 40.0}, {"", 12.0}}
	if !reflect.DeepEqual(groupsOf(r), want) || r.Total != 302 || r.Count != 5 || r.Currency != "EUR" || r.Op != "sum" || r.Field != "amount" {
		t.Fatalf("%+v", r)
	}
	if r.Groups[0].Label != "housing" || r.Groups[3].Label != "(none)" || r.Groups[1].Count != 2 {
		t.Fatalf("%+v", r.Groups)
	}

	// ops
	one := func(op string) float64 {
		return f.agg(f.ana, AggregateRequest{Filter: Filter{Types: []string{"expense"}, Range: "this_month"}, Op: op, Field: "amount"}).Total
	}
	if one("sum") != 302 || one("avg") != 60.4 || one("min") != 12 || one("max") != 150 || one("count") != 5 {
		t.Fatalf("sum %v avg %v min %v max %v count %v", one("sum"), one("avg"), one("min"), one("max"), one("count"))
	}
	// default op is count and needs no field
	c := f.agg(f.ana, AggregateRequest{Filter: Filter{Range: "this_month"}})
	if c.Total != 6 || len(c.Groups) != 0 {
		t.Fatalf("%+v", c)
	}
	// empty result: zeros, no error
	e := f.agg(f.ana, AggregateRequest{Filter: Filter{Types: []string{"expense"}, Range: "today"}, Op: "max", Field: "amount", GroupBy: "category"})
	if e.Total != 0 || e.Count != 0 || len(e.Groups) != 0 || e.Groups == nil {
		t.Fatalf("%+v", e)
	}

	// by type, author, tag, boolean-less count
	r = f.agg(f.ana, AggregateRequest{Filter: Filter{Range: "this_month"}, GroupBy: "type"})
	if g := groupsOf(r); !reflect.DeepEqual(g, [][2]any{{"expense", 5.0}, {"note", 1.0}}) || r.Groups[0].Label != "Expense" {
		t.Fatalf("%v", g)
	}
	r = f.agg(f.ana, AggregateRequest{Filter: Filter{Types: []string{"expense"}, Range: "this_month"}, Op: "sum", Field: "amount", GroupBy: "author"})
	if len(r.Groups) != 2 || r.Groups[0].Label != "Ana" || r.Groups[0].Value != 244.4 || r.Groups[1].Label != "Luis" || r.Groups[1].Value != 57.6 || r.Groups[0].Key != f.anaUser.ID {
		t.Fatalf("%+v", r.Groups)
	}
	r = f.agg(f.ana, AggregateRequest{Filter: Filter{Types: []string{"expense"}, Range: "this_month"}, Op: "sum", Field: "amount", GroupBy: "tag"})
	if g := groupsOf(r); !reflect.DeepEqual(g, [][2]any{{"", 162.0}, {"weekly", 100.0}, {"kids", 57.6}}) || r.Groups[0].Label != "(no tag)" || r.Total != 302 {
		t.Fatalf("%v", g)
	}
}

func TestTimeGroupsChronologicalInCollectionTZ(t *testing.T) {
	f := newFixture(t)
	f.at("2027-02-10 12:00")
	add := func(dt string, amt float64) {
		f.add(f.ana, CreateEntryInput{Type: "event", Title: dt, Data: map[string]any{"starts_at": dt}, Tags: nil, Date: ""})
		_ = amt
	}
	for _, d := range []string{"2027-01-03T10:00", "2026-11-30T23:30", "2026-12-01T00:30", "2026-12-15T09:00", "2026-12-14T09:00"} {
		add(d, 1)
	}
	m := f.agg(f.ana, AggregateRequest{Filter: Filter{Types: []string{"event"}}, GroupBy: "month"})
	if g := groupsOf(m); !reflect.DeepEqual(g, [][2]any{{"2026-11", 1.0}, {"2026-12", 3.0}, {"2027-01", 1.0}}) {
		t.Fatalf("month: %v", g)
	}
	// 2026-12-01 00:30 Madrid is 2026-11-30 23:30 UTC: it must still land in December
	d := f.agg(f.ana, AggregateRequest{Filter: Filter{Types: []string{"event"}}, GroupBy: "day"})
	if len(d.Groups) != 5 || d.Groups[0].Key != "2026-11-30" || d.Groups[1].Key != "2026-12-01" || d.Groups[4].Key != "2027-01-03" {
		t.Fatalf("day: %v", groupsOf(d))
	}
	// weeks start Monday: 2026-12-14 (Mon) and 2026-12-15 share a week; 2026-11-30 is a Monday
	w := f.agg(f.ana, AggregateRequest{Filter: Filter{Types: []string{"event"}}, GroupBy: "week"})
	if g := groupsOf(w); !reflect.DeepEqual(g, [][2]any{{"2026-11-30", 2.0}, {"2026-12-14", 2.0}, {"2026-12-28", 1.0}}) {
		t.Fatalf("week: %v", g)
	}
}

func TestAggregateFieldGroupsAndErrors(t *testing.T) {
	f := newFixture(t)
	f.add(f.ana, CreateEntryInput{Type: "expense", Title: "e1", Data: map[string]any{"amount": 1, "paid_by": "me"}})
	f.add(f.ana, CreateEntryInput{Type: "expense", Title: "e2", Data: map[string]any{"amount": 2, "paid_by": f.luisUser.Email}})
	f.add(f.ana, CreateEntryInput{Type: "expense", Title: "e3", Data: map[string]any{"amount": 3, "paid_by": "luis"}})
	f.add(f.ana, CreateEntryInput{Type: "task", Title: "t1", Data: map[string]any{"done": true}})
	f.add(f.ana, CreateEntryInput{Type: "task", Title: "t2", Data: map[string]any{"done": true}})
	f.add(f.ana, CreateEntryInput{Type: "task", Title: "t3"})
	by := func(g string) *AggregateResult {
		return f.agg(f.ana, AggregateRequest{Filter: Filter{Types: []string{"task"}}, GroupBy: g})
	}
	r := f.agg(f.ana, AggregateRequest{Filter: Filter{Types: []string{"expense"}}, GroupBy: "paid_by"})
	if len(r.Groups) != 2 || r.Groups[0].Label != "Luis" || r.Groups[0].Value != 2 || r.Groups[1].Label != "Ana" {
		t.Fatalf("%+v", r.Groups)
	}
	r = by("done")
	if g := groupsOf(r); !reflect.DeepEqual(g, [][2]any{{"true", 2.0}, {"", 1.0}}) {
		t.Fatalf("%v", g)
	}

	_, err := f.s.CreateType(f.ctx, f.ana, f.casa.ID, TypeInput{Key: "film", Name: "Film", Fields: []FieldDef{
		{Key: "genres", Kind: KindMultiSelect, Options: []string{"comedy", "drama"}}, {Key: "rating", Kind: KindNumber}, {Key: "title2", Kind: KindText}}})
	mustOK(t, err)
	f.add(f.ana, CreateEntryInput{Type: "film", Title: "x", Data: map[string]any{"genres": []any{"comedy", "drama"}, "rating": 4}})
	f.add(f.ana, CreateEntryInput{Type: "film", Title: "y", Data: map[string]any{"genres": []any{"drama"}, "rating": 2}})
	f.add(f.ana, CreateEntryInput{Type: "film", Title: "z"})
	r = f.agg(f.ana, AggregateRequest{Filter: Filter{Types: []string{"film"}}, Op: "avg", Field: "rating", GroupBy: "genres"})
	if g := groupsOf(r); !reflect.DeepEqual(g, [][2]any{{"comedy", 4.0}, {"drama", 3.0}}) && !reflect.DeepEqual(g, [][2]any{{"drama", 3.0}, {"comedy", 4.0}}) {
		t.Fatalf("%v", g)
	}
	if r.Currency != "" || r.Total != 3 || r.Count != 2 {
		t.Fatalf("%+v", r)
	}

	// errors
	ag := func(req AggregateRequest) error {
		req.Collection = f.casa.ID
		_, err := f.s.Aggregate(f.ctx, f.ana, req)
		return err
	}
	msg := fieldErr(t, ag(AggregateRequest{Op: "sum", Field: "location"}), "field")
	if !strings.Contains(msg, "not numeric") || !strings.Contains(msg, "amount") {
		t.Fatal(msg)
	}
	fieldErr(t, ag(AggregateRequest{Op: "sum", Field: "title2"}), "field")
	fieldErr(t, ag(AggregateRequest{Op: "sum"}), "field")
	fieldErr(t, ag(AggregateRequest{Op: "sum", Field: "ghost"}), "field")
	fieldErr(t, ag(AggregateRequest{Op: "median", Field: "amount"}), "op")
	fieldErr(t, ag(AggregateRequest{GroupBy: "rating"}), "group_by")
	fieldErr(t, ag(AggregateRequest{GroupBy: "ghost"}), "group_by")
	fieldErr(t, ag(AggregateRequest{GroupBy: "x'; drop table entries"}), "group_by")
	// "amount" is money in expense but numeric+money elsewhere is fine; mixing with text is not
	_, err = f.s.CreateType(f.ctx, f.ana, f.casa.ID, TypeInput{Key: "gift", Name: "Gift", Fields: []FieldDef{{Key: "amount", Kind: KindText}}})
	mustOK(t, err)
	fieldErr(t, ag(AggregateRequest{Op: "sum", Field: "amount"}), "field")
	_, err = f.s.Aggregate(f.ctx, f.eve, AggregateRequest{Filter: Filter{Collection: f.casa.ID}})
	mustKind(t, err, NotFound)
}

func TestAggregateFieldCurrency(t *testing.T) {
	f := newFixture(t)
	_, err := f.s.CreateType(f.ctx, f.ana, f.casa.ID, TypeInput{Key: "trip", Name: "Trip", Fields: []FieldDef{{Key: "cost", Kind: KindMoney, Currency: "USD"}}})
	mustOK(t, err)
	f.add(f.ana, CreateEntryInput{Type: "trip", Title: "NYC", Data: map[string]any{"cost": 1200}})
	r := f.agg(f.ana, AggregateRequest{Filter: Filter{Types: []string{"trip"}}, Op: "sum", Field: "cost"})
	if r.Currency != "USD" || r.Total != 1200 {
		t.Fatalf("%+v", r)
	}
}
