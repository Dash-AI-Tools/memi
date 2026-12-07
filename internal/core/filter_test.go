package core

import (
	"strings"
	"testing"
)

func titles(r *SearchResult) []string {
	out := make([]string, len(r.Entries))
	for i, e := range r.Entries {
		out[i] = e.Title
	}
	return out
}

func same(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %v want %v", got, want)
	}
}

func (f *fixture) search(actor Actor, flt Filter) *SearchResult {
	f.t.Helper()
	flt.Collection = f.casa.ID
	r, err := f.s.Search(f.ctx, actor, flt)
	if err != nil {
		f.t.Fatalf("search %+v: %v", flt, err)
	}
	return r
}

func (f *fixture) searchErr(actor Actor, flt Filter) error {
	f.t.Helper()
	flt.Collection = f.casa.ID
	_, err := f.s.Search(f.ctx, actor, flt)
	if err == nil {
		f.t.Fatalf("search %+v should fail", flt)
	}
	return err
}

func TestSearchUpcomingReminders(t *testing.T) {
	f := newFixture(t)
	f.at("2026-12-09 12:00")
	f.add(f.ana, CreateEntryInput{Type: "reminder", Title: "r-today", Data: map[string]any{"remind_at": "2026-12-09T18:00"}})
	f.add(f.ana, CreateEntryInput{Type: "reminder", Title: "r-done", Data: map[string]any{"remind_at": "2026-12-10T09:00", "done": true}})
	f.add(f.ana, CreateEntryInput{Type: "reminder", Title: "r-tomorrow", Data: map[string]any{"remind_at": "2026-12-10T10:00"}})
	f.add(f.ana, CreateEntryInput{Type: "reminder", Title: "r-explicit-false", Data: map[string]any{"remind_at": "2026-12-12T10:00", "done": false}})
	f.add(f.ana, CreateEntryInput{Type: "reminder", Title: "r-far", Data: map[string]any{"remind_at": "2026-12-30T10:00"}})
	f.add(f.ana, CreateEntryInput{Type: "reminder", Title: "r-past", Data: map[string]any{"remind_at": "2026-12-01T10:00"}})
	f.add(f.ana, CreateEntryInput{Type: "note", Title: "n"})

	r := f.search(f.luis, Filter{Types: []string{"reminder"}, Range: "next_7d", Sort: "date_asc",
		Where: []Where{{Field: "done", Op: "neq", Value: true}}})
	same(t, titles(r), []string{"r-today", "r-tomorrow", "r-explicit-false"})
	if r.Total != 3 {
		t.Fatal(r.Total)
	}
	// total ignores paging
	r = f.search(f.luis, Filter{Types: []string{"reminder"}, Sort: "date_asc", Limit: 2, Offset: 1})
	same(t, titles(r), []string{"r-today", "r-done"})
	if r.Total != 6 {
		t.Fatal(r.Total)
	}
	// default sort is newest first
	r = f.search(f.luis, Filter{Types: []string{"reminder"}, Limit: 1})
	same(t, titles(r), []string{"r-far"})
}

func TestSearchTextQuery(t *testing.T) {
	f := newFixture(t)
	f.add(f.ana, CreateEntryInput{Type: "note", Title: "Dentist appointment", Body: "bring insurance card"})
	f.add(f.ana, CreateEntryInput{Type: "note", Title: "Dentist cancelled", Body: "reschedule"})
	f.add(f.ana, CreateEntryInput{Type: "note", Title: "Vet", Body: "dentist for the dog", Tags: []string{"pets"}})
	f.add(f.ana, CreateEntryInput{Type: "event", Title: "Party", Data: map[string]any{"starts_at": "2026-12-20T20:00", "location": "Calle Mayor"}})
	f.add(f.ana, CreateEntryInput{Type: "note", Title: "Misc", Tags: []string{"mayor"}})

	got := func(q string) []string {
		r := f.search(f.ana, Filter{Query: q, Sort: "created_desc"})
		return titles(r)
	}
	same(t, got("dentist -cancelled"), []string{"Vet", "Dentist appointment"})
	same(t, got(`"insurance card"`), []string{"Dentist appointment"})
	same(t, got("vet OR party"), []string{"Party", "Vet"})
	same(t, got("mayor"), []string{"Misc", "Party"}) // tags and text field values are searchable
	same(t, got("  "), []string{"Misc", "Party", "Vet", "Dentist cancelled", "Dentist appointment"})
	// relevance: title matches (weight A) outrank body matches (B)
	r := f.search(f.ana, Filter{Query: "dentist", Sort: "relevance"})
	if len(r.Entries) != 3 || r.Entries[2].Title != "Vet" {
		t.Fatalf("relevance order: %v", titles(r))
	}
	err := f.searchErr(f.ana, Filter{Sort: "relevance"})
	fieldErr(t, err, "sort")
	fieldErr(t, f.searchErr(f.ana, Filter{Sort: "random"}), "sort")
}

func TestSearchTagsAuthorTypes(t *testing.T) {
	f := newFixture(t)
	f.add(f.ana, CreateEntryInput{Type: "note", Title: "a", Tags: []string{"health", "kids"}})
	f.add(f.luis, CreateEntryInput{Type: "note", Title: "b", Tags: []string{"health"}})
	f.add(f.luis, CreateEntryInput{Type: "task", Title: "c", Tags: []string{"kids", "health"}})
	s := func(flt Filter) []string { r := f.search(f.ana, flt); return titles(r) }
	same(t, s(Filter{Tags: []string{"Health", "kids"}, Sort: "date_asc"}), []string{"a", "c"})
	same(t, s(Filter{Author: "Luis", Sort: "date_asc"}), []string{"b", "c"})
	same(t, s(Filter{Author: "me", Sort: "date_asc"}), []string{"a"})
	same(t, s(Filter{Author: f.luisUser.Email, Types: []string{"task"}}), []string{"c"})
	same(t, s(Filter{Author: f.luisUser.ID, Types: []string{"note", "task"}, Sort: "date_asc"}), []string{"b", "c"})
	if msg := fieldErr(t, f.searchErr(f.ana, Filter{Author: "Nobody"}), "author"); !strings.Contains(msg, "Members:") {
		t.Fatal(msg)
	}
	// viewers see the same; outsiders cannot search at all
	_, err := f.s.Search(f.ctx, f.eve, Filter{Collection: f.casa.ID})
	mustKind(t, err, NotFound)
}

func TestSearchUnknownTypeListsKeys(t *testing.T) {
	f := newFixture(t)
	err := f.searchErr(f.ana, Filter{Types: []string{"recipe"}})
	msg := fieldErr(t, err, "types")
	for _, k := range []string{"note", "event", "reminder", "task", "goal", "expense", "debt"} {
		if !strings.Contains(msg, k) {
			t.Fatalf("message should list %s: %s", k, msg)
		}
	}
}

func TestSearchAbsoluteAndRelativeRangesTogether(t *testing.T) {
	f := newFixture(t)
	f.at("2026-12-09 12:00")
	for _, d := range []string{"2026-11-30", "2026-12-01", "2026-12-15", "2026-12-31", "2027-01-01"} {
		f.add(f.ana, CreateEntryInput{Type: "expense", Title: d, Data: map[string]any{"amount": 1, "spent_on": d}})
	}
	f.add(f.ana, CreateEntryInput{Type: "event", Title: "evening", Data: map[string]any{"starts_at": "2026-12-15T23:30"}})
	s := func(flt Filter) []string { flt.Sort = "date_asc"; r := f.search(f.ana, flt); return titles(r) }
	same(t, s(Filter{From: "2026-12-01", To: "2026-12-31"}), []string{"2026-12-01", "2026-12-15", "evening", "2026-12-31"})
	same(t, s(Filter{From: "2026-12-15"}), []string{"2026-12-15", "evening", "2026-12-31", "2027-01-01"})
	same(t, s(Filter{To: "2026-12-15"}), []string{"2026-11-30", "2026-12-01", "2026-12-15", "evening"})
	same(t, s(Filter{From: "2026-12-15T23:00:00+01:00", To: "2026-12-15T23:30:00+01:00"}), []string{"evening"})
	same(t, s(Filter{Range: "this_month", Types: []string{"expense"}}), []string{"2026-12-01", "2026-12-15", "2026-12-31"})
	same(t, s(Filter{Range: "last_month"}), []string{"2026-11-30"})
	same(t, s(Filter{Range: "this_year", Types: []string{"expense"}}), []string{"2026-11-30", "2026-12-01", "2026-12-15", "2026-12-31"})
	same(t, s(Filter{Range: "upcoming", Types: []string{"expense"}}), []string{"2026-12-15", "2026-12-31", "2027-01-01"})
	same(t, s(Filter{Range: "past", Types: []string{"expense"}}), []string{"2026-11-30", "2026-12-01"})
	fieldErr(t, f.searchErr(f.ana, Filter{Range: "this_month", From: "2026-01-01"}), "range")
	fieldErr(t, f.searchErr(f.ana, Filter{Range: "fortnight"}), "range")
	fieldErr(t, f.searchErr(f.ana, Filter{From: "x"}), "from")
	fieldErr(t, f.searchErr(f.ana, Filter{From: "2026-12-10", To: "2026-12-01"}), "to")
}

func TestWhereOperators(t *testing.T) {
	f := newFixture(t)
	mk := func(title string, amount any, extra map[string]any) {
		d := map[string]any{"amount": amount}
		for k, v := range extra {
			d[k] = v
		}
		f.add(f.ana, CreateEntryInput{Type: "expense", Title: title, Data: d})
	}
	mk("e10", 10, map[string]any{"category": "groceries", "paid_by": "me", "spent_on": "2026-12-01"})
	mk("e20", 20.5, map[string]any{"category": "dining", "paid_by": f.luisUser.Email, "spent_on": "2026-12-10"})
	mk("e30", "30", map[string]any{"category": "dining"})
	f.add(f.ana, CreateEntryInput{Type: "task", Title: "t1", Data: map[string]any{"done": true}})
	f.add(f.ana, CreateEntryInput{Type: "task", Title: "t2", Data: map[string]any{"done": false}})
	f.add(f.ana, CreateEntryInput{Type: "task", Title: "t3"})
	_, err := f.s.CreateType(f.ctx, f.ana, f.casa.ID, TypeInput{Key: "film", Name: "Film", Fields: []FieldDef{
		{Key: "genres", Kind: KindMultiSelect, Options: []string{"comedy", "drama"}}, {Key: "seen_at", Kind: KindDateTime}, {Key: "site", Kind: KindURL}}})
	mustOK(t, err)
	f.add(f.ana, CreateEntryInput{Type: "film", Title: "f1", Data: map[string]any{"genres": []any{"comedy", "drama"}, "seen_at": "2026-12-01T20:00", "site": "https://a.example/Wonder_ful%25"}})
	f.add(f.ana, CreateEntryInput{Type: "film", Title: "f2", Data: map[string]any{"genres": []any{"drama"}, "seen_at": "2026-12-05T20:00"}})
	f.add(f.ana, CreateEntryInput{Type: "film", Title: "f3"})

	w := func(types string, field, op string, v any) []string {
		flt := Filter{Types: []string{types}, Where: []Where{{Field: field, Op: op, Value: v}}, Sort: "created_desc"}
		r := f.search(f.ana, flt)
		out := titles(r)
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
		return out
	}
	// numbers
	same(t, w("expense", "amount", "eq", 10), []string{"e10"})
	same(t, w("expense", "amount", "eq", "20.5"), []string{"e20"})
	same(t, w("expense", "amount", "neq", 10), []string{"e20", "e30"})
	same(t, w("expense", "amount", "gt", 10), []string{"e20", "e30"})
	same(t, w("expense", "amount", "gte", 20.5), []string{"e20", "e30"})
	same(t, w("expense", "amount", "lt", 20.5), []string{"e10"})
	same(t, w("expense", "amount", "lte", 20.5), []string{"e10", "e20"})
	// select (case-insensitive), person, date
	same(t, w("expense", "category", "eq", "DINING"), []string{"e20", "e30"})
	same(t, w("expense", "category", "neq", "dining"), []string{"e10"})
	same(t, w("expense", "category", "contains", "roc"), []string{"e10"})
	same(t, w("expense", "paid_by", "eq", "me"), []string{"e10"})
	same(t, w("expense", "paid_by", "eq", "Luis"), []string{"e20"})
	same(t, w("expense", "paid_by", "neq", "Luis"), []string{"e10", "e30"})
	same(t, w("expense", "spent_on", "gte", "2026-12-05"), []string{"e20"})
	same(t, w("expense", "spent_on", "lt", "2026-12-05"), []string{"e10"})
	same(t, w("expense", "spent_on", "eq", "2026-12-10"), []string{"e20"})
	// booleans: neq and not_exists include entries without a value
	same(t, w("task", "done", "eq", true), []string{"t1"})
	same(t, w("task", "done", "neq", true), []string{"t2", "t3"})
	same(t, w("task", "done", "eq", "false"), []string{"t2"})
	same(t, w("task", "done", "exists", nil), []string{"t1", "t2"})
	same(t, w("task", "done", "not_exists", nil), []string{"t3"})
	same(t, w("expense", "category", "exists", nil), []string{"e10", "e20", "e30"})
	same(t, w("expense", "paid_by", "not_exists", nil), []string{"e30"})
	// multiselect, datetime, text wildcard escaping
	same(t, w("film", "genres", "contains", "comedy"), []string{"f1"})
	same(t, w("film", "genres", "eq", "Drama"), []string{"f1", "f2"})
	same(t, w("film", "genres", "neq", "comedy"), []string{"f2", "f3"})
	same(t, w("film", "seen_at", "gt", "2026-12-02"), []string{"f2"})
	same(t, w("film", "seen_at", "lte", "2026-12-01T20:00:00+01:00"), []string{"f1"})
	same(t, w("film", "site", "contains", "wonder_ful%"), []string{"f1"})
	same(t, w("film", "site", "contains", "wonder%ful"), nil)
	same(t, w("film", "site", "contains", "wonderXful"), nil)
	// multiple conditions AND together; field resolved across all types when no types given
	r := f.search(f.ana, Filter{Where: []Where{{Field: "category", Op: "eq", Value: "dining"}, {Field: "amount", Op: "gt", Value: 25}}})
	same(t, titles(r), []string{"e30"})

	// errors
	bad := []struct {
		key string
		w   Where
	}{
		{"where[0]", Where{Field: "nope", Op: "eq", Value: 1}},
		{"where[0]", Where{Field: "amount", Op: "approx", Value: 1}},
		{"where[0]", Where{Field: "amount", Op: "eq"}},
		{"where[0]", Where{Field: "amount", Op: "gt", Value: "lots"}},
		{"where[0]", Where{Field: "category", Op: "gt", Value: "a"}},
		{"where[0]", Where{Field: "amount", Op: "contains", Value: "1"}},
		{"where[0]", Where{Field: "done", Op: "eq", Value: "perhaps"}},
		{"where[0]", Where{Field: "spent_on", Op: "gt", Value: "yesterday"}},
		{"where[0]", Where{Field: "paid_by", Op: "eq", Value: "Zed"}},
		{"where[0]", Where{Field: "amount'; DROP TABLE entries;--", Op: "eq", Value: 1}},
		{"where[0]", Where{Field: "AMOUNT", Op: "eq", Value: 1}},
	}
	for _, b := range bad {
		err := f.searchErr(f.ana, Filter{Where: []Where{b.w}})
		fieldErr(t, err, b.key)
	}
	// field must exist in the filtered types
	err = f.searchErr(f.ana, Filter{Types: []string{"task"}, Where: []Where{{Field: "amount", Op: "gt", Value: 1}}})
	if msg := fieldErr(t, err, "where[0]"); !strings.Contains(msg, "assignee") {
		t.Fatalf("should list valid fields: %s", msg)
	}
}

func TestWhereMixedKindsRejectedAndInjectionSafe(t *testing.T) {
	f := newFixture(t)
	_, err := f.s.CreateType(f.ctx, f.ana, f.casa.ID, TypeInput{Key: "gift", Name: "Gift", Fields: []FieldDef{{Key: "amount", Kind: KindText}}})
	mustOK(t, err)
	err = f.searchErr(f.ana, Filter{Where: []Where{{Field: "amount", Op: "eq", Value: 1}}})
	fieldErr(t, err, "where[0]")
	// values that look like SQL are plain data
	f.add(f.ana, CreateEntryInput{Type: "gift", Title: "g", Data: map[string]any{"amount": "x' OR '1'='1"}})
	r := f.search(f.ana, Filter{Types: []string{"gift"}, Where: []Where{{Field: "amount", Op: "eq", Value: "x' OR '1'='2"}}})
	if r.Total != 0 {
		t.Fatal("injection-looking value matched")
	}
	r = f.search(f.ana, Filter{Types: []string{"gift"}, Query: "x'); DROP TABLE entries;--"})
	if r.Total != 0 {
		t.Fatal(r.Total)
	}
}

func TestSearchLimits(t *testing.T) {
	f := newFixture(t)
	for i := 0; i < 25; i++ {
		f.add(f.ana, CreateEntryInput{Type: "note", Title: "n"})
	}
	if r := f.search(f.ana, Filter{}); len(r.Entries) != 20 || r.Total != 25 {
		t.Fatalf("%d %d", len(r.Entries), r.Total)
	}
	if r := f.search(f.ana, Filter{Limit: 1000}); len(r.Entries) != 25 {
		t.Fatalf("%d", len(r.Entries))
	}
	if r := f.search(f.ana, Filter{Limit: 5, Offset: 22}); len(r.Entries) != 3 || r.Total != 25 {
		t.Fatalf("%d", len(r.Entries))
	}
}

func TestSearchDefaultCollectionAndIsolation(t *testing.T) {
	f := newFixture(t)
	f.add(f.ana, CreateEntryInput{Type: "note", Title: "in casa"})
	personal, err := f.s.ResolveCollection(f.ctx, f.ana, "")
	mustOK(t, err)
	_, err = f.s.CreateEntry(f.ctx, f.ana, personal.ID, CreateEntryInput{Type: "note", Title: "mine"})
	mustOK(t, err)
	r, err := f.s.Search(f.ctx, f.ana, Filter{})
	mustOK(t, err)
	same(t, titles(r), []string{"mine"})
	r, err = f.s.Search(f.ctx, f.ana, Filter{Collection: "casa"})
	mustOK(t, err)
	same(t, titles(r), []string{"in casa"})
}
