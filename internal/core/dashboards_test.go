package core

import (
	"strings"
	"testing"
)

func (f *fixture) overview() *Dashboard {
	f.t.Helper()
	ds, err := f.s.ListDashboards(f.ctx, f.ana, f.casa.ID)
	mustOK(f.t, err)
	for i := range ds {
		if ds[i].Name == "Overview" {
			return &ds[i]
		}
	}
	f.t.Fatal("no Overview dashboard")
	return nil
}

func TestSeededOverviewValidatesAndComputesOnEmptyCollection(t *testing.T) {
	f := newFixture(t)
	d := f.overview()
	// the seeded views pass the same validation as user-saved ones
	saved, err := f.s.SaveDashboard(f.ctx, f.ana, f.casa.ID, SaveDashboardInput{ID: d.ID, Name: d.Name, Description: d.Description, Views: d.Views})
	mustOK(t, err)
	if len(saved.Views) != 6 {
		t.Fatalf("%d views", len(saved.Views))
	}
	res, err := f.s.ComputeDashboard(f.ctx, f.ana, d.ID, Overrides{})
	mustOK(t, err)
	if len(res.Views) != 6 {
		t.Fatalf("%d views", len(res.Views))
	}
	for _, v := range res.Views {
		if v.Error != "" || len(v.Entries) != 0 || v.Value != 0 || len(v.Groups) != 0 {
			t.Errorf("view %q should be empty without errors: %+v", v.Title, v)
		}
	}
	// and in a personal collection
	p, err := f.s.ResolveCollection(f.ctx, f.ana, "")
	mustOK(t, err)
	pds, err := f.s.ListDashboards(f.ctx, f.ana, p.ID)
	mustOK(t, err)
	res, err = f.s.ComputeDashboard(f.ctx, f.ana, pds[0].ID, Overrides{Range: "this_week", Author: "me", Tags: []string{"x"}, Query: "milk"})
	mustOK(t, err)
	for _, v := range res.Views {
		if v.Error != "" {
			t.Errorf("view %q: %s", v.Title, v.Error)
		}
	}
}

func TestOverviewComputesWithData(t *testing.T) {
	f := newFixture(t)
	f.at("2026-12-09 12:00")
	d := f.overview()
	f.add(f.ana, CreateEntryInput{Type: "reminder", Title: "r-open", Data: map[string]any{"remind_at": "2026-12-12T09:00"}})
	f.add(f.ana, CreateEntryInput{Type: "reminder", Title: "r-done", Data: map[string]any{"remind_at": "2026-12-11T09:00", "done": true}})
	f.add(f.ana, CreateEntryInput{Type: "event", Title: "party", Data: map[string]any{"starts_at": "2026-12-10T21:00"}})
	f.add(f.ana, CreateEntryInput{Type: "task", Title: "far", Data: map[string]any{"due": "2027-03-01"}})
	f.add(f.ana, CreateEntryInput{Type: "expense", Title: "s1", Data: map[string]any{"amount": 30, "category": "groceries", "spent_on": "2026-12-02"}})
	f.add(f.luis, CreateEntryInput{Type: "expense", Title: "s2", Data: map[string]any{"amount": 20, "category": "dining", "spent_on": "2026-12-03"}})
	f.add(f.ana, CreateEntryInput{Type: "debt", Title: "d1", Data: map[string]any{"amount": 15, "owed_by": "Pepe"}})
	f.add(f.ana, CreateEntryInput{Type: "debt", Title: "d2", Data: map[string]any{"amount": 9, "settled": true}})
	f.add(f.ana, CreateEntryInput{Type: "goal", Title: "g1", Data: map[string]any{"status": "active"}})
	f.add(f.ana, CreateEntryInput{Type: "goal", Title: "g2", Data: map[string]any{"status": "dropped"}})
	f.add(f.ana, CreateEntryInput{Type: "note", Title: "n1"})

	res, err := f.s.ComputeDashboard(f.ctx, f.ana, d.ID, Overrides{})
	mustOK(t, err)
	v := res.Views
	var comingUp []string
	for _, e := range v[0].Entries {
		comingUp = append(comingUp, e.Title)
	}
	if strings.Join(comingUp, ",") != "party,r-open" {
		t.Errorf("coming up: %v", comingUp)
	}
	if v[1].Value != 50 || v[1].Currency != "EUR" || v[1].Op != "sum" {
		t.Errorf("spent: %+v", v[1])
	}
	if len(v[2].Groups) != 2 || v[2].Groups[0].Key != "groceries" || v[2].Groups[0].Value != 30 {
		t.Errorf("breakdown: %+v", v[2].Groups)
	}
	if len(v[3].Entries) != 1 || v[3].Entries[0].Title != "d1" || strings.Join(v[3].Columns, ",") != "title,amount,owed_by,owed_to,due" {
		t.Errorf("debts: %+v", v[3])
	}
	if len(v[4].Entries) != 1 || v[4].Entries[0].Title != "g1" {
		t.Errorf("goals: %+v", v[4])
	}
	if len(v[5].Entries) != 1 || v[5].Entries[0].Title != "n1" {
		t.Errorf("notes: %+v", v[5])
	}
}

func TestDashboardOverrides(t *testing.T) {
	f := newFixture(t)
	f.at("2026-12-09 12:00")
	f.add(f.ana, CreateEntryInput{Type: "expense", Title: "dec-ana", Tags: []string{"food"}, Data: map[string]any{"amount": 10, "spent_on": "2026-12-02"}})
	f.add(f.luis, CreateEntryInput{Type: "expense", Title: "dec-luis", Tags: []string{"food", "kids"}, Data: map[string]any{"amount": 20, "spent_on": "2026-12-03", "category": "dining"}})
	f.add(f.luis, CreateEntryInput{Type: "expense", Title: "nov-luis", Tags: []string{"food"}, Data: map[string]any{"amount": 40, "spent_on": "2026-11-15"}})
	f.add(f.luis, CreateEntryInput{Type: "note", Title: "luis note about milk", Date: "2026-12-04"})

	d, err := f.s.SaveDashboard(f.ctx, f.ana, f.casa.ID, SaveDashboardInput{Name: "Money", Views: []View{
		{Title: "Total", Kind: ViewMetric, Op: "sum", Field: "amount", Filter: Filter{Types: []string{"expense"}, Range: "this_month"}},
		{Title: "By who", Kind: ViewBreakdown, Op: "sum", Field: "amount", GroupBy: "author", Filter: Filter{Types: []string{"expense"}}},
		{Title: "All", Kind: ViewList, Filter: Filter{Query: "milk"}},
	}})
	mustOK(t, err)
	compute := func(o Overrides) []ViewResult {
		res, err := f.s.ComputeDashboard(f.ctx, f.ana, d.ID, o)
		mustOK(t, err)
		return res.Views
	}
	v := compute(Overrides{})
	if v[0].Value != 30 || v[1].Value != 70 || len(v[1].Groups) != 2 {
		t.Fatalf("baseline %+v / %+v", v[0], v[1])
	}
	if v[1].Total != 3 {
		t.Fatalf("breakdown counts %d", v[1].Total)
	}
	// author narrows every view
	v = compute(Overrides{Author: "Luis"})
	if v[0].Value != 20 || len(v[1].Groups) != 1 || v[1].Groups[0].Label != "Luis" || len(v[2].Entries) != 1 {
		t.Fatalf("author: %+v", v)
	}
	v = compute(Overrides{Author: "Ana"})
	if v[0].Value != 10 || len(v[2].Entries) != 0 {
		t.Fatalf("author ana: %+v", v)
	}
	// the override range REPLACES view ranges (this_month -> last_month) and applies to views without one
	v = compute(Overrides{Range: "last_month"})
	if v[0].Value != 40 || v[1].Groups[0].Value != 40 || len(v[1].Groups) != 1 || len(v[2].Entries) != 0 {
		t.Fatalf("range: %+v", v)
	}
	v = compute(Overrides{From: "2026-11-01", To: "2026-12-31"})
	if v[0].Value != 70 {
		t.Fatalf("absolute override replaces this_month: %+v", v[0])
	}
	// tags add to the view's, query ANDs with the view's own query
	v = compute(Overrides{Tags: []string{"kids"}})
	if v[0].Value != 20 {
		t.Fatalf("tags: %+v", v[0])
	}
	v = compute(Overrides{Query: "luis"})
	if len(v[2].Entries) != 1 {
		t.Fatalf("query: %+v", v[2])
	}
	v = compute(Overrides{Query: "-milk"})
	if len(v[2].Entries) != 0 {
		t.Fatalf("query exclusion should narrow: %+v", v[2])
	}
	// invalid overrides fail the whole call
	_, err = f.s.ComputeDashboard(f.ctx, f.ana, d.ID, Overrides{Range: "someday"})
	fieldErr(t, err, "range")
	_, err = f.s.ComputeDashboard(f.ctx, f.ana, d.ID, Overrides{Author: "Nobody"})
	fieldErr(t, err, "author")
}

func TestDashboardViewValidation(t *testing.T) {
	f := newFixture(t)
	save := func(views ...View) error {
		_, err := f.s.SaveDashboard(f.ctx, f.ana, f.casa.ID, SaveDashboardInput{Name: "X", Views: views})
		return err
	}
	exp := Filter{Types: []string{"expense"}}
	bad := map[string]View{
		"no title":                  {Kind: ViewList},
		"bad kind":                  {Title: "t", Kind: "chart"},
		"bad width":                 {Title: "t", Kind: ViewList, Width: "wide"},
		"limit":                     {Title: "t", Kind: ViewList, Limit: 500},
		"unknown type":              {Title: "t", Kind: ViewList, Filter: Filter{Types: []string{"nope"}}},
		"bad range":                 {Title: "t", Kind: ViewList, Filter: Filter{Range: "someday"}},
		"bad where field":           {Title: "t", Kind: ViewList, Filter: Filter{Where: []Where{{Field: "ghost", Op: "eq", Value: 1}}}},
		"metric text sum":           {Title: "t", Kind: ViewMetric, Op: "sum", Field: "category", Filter: exp},
		"metric no field":           {Title: "t", Kind: ViewMetric, Op: "sum", Filter: exp},
		"metric field not in types": {Title: "t", Kind: ViewMetric, Op: "sum", Field: "amount", Filter: Filter{Types: []string{"note"}}},
		"bad op":                    {Title: "t", Kind: ViewMetric, Op: "median", Field: "amount", Filter: exp},
		"breakdown nogrp":           {Title: "t", Kind: ViewBreakdown, Op: "count"},
		"breakdown bad grp":         {Title: "t", Kind: ViewBreakdown, GroupBy: "ghost"},
		"breakdown num grp":         {Title: "t", Kind: ViewBreakdown, GroupBy: "amount", Filter: exp},
		"bad column":                {Title: "t", Kind: ViewTable, Columns: []string{"title", "ghost"}, Filter: exp},
		"relevance":                 {Title: "t", Kind: ViewList, Filter: Filter{Sort: "relevance"}},
	}
	for name, v := range bad {
		err := save(View{Title: "ok", Kind: ViewList}, v)
		e, ok := AsError(err)
		if !ok || e.Kind != Validation || e.Fields["views[1]"] == "" {
			t.Errorf("%s: want validation error on views[1], got %v", name, err)
		}
	}
	// the message identifies the view and says why
	err := save(View{Title: "Spend", Kind: ViewMetric, Op: "sum", Field: "category", Filter: exp})
	e, _ := AsError(err)
	if !strings.Contains(e.Fields["views[0]"], `"Spend"`) || !strings.Contains(e.Fields["views[0]"], "not numeric") || !strings.Contains(e.Message, "views[0]") {
		t.Fatalf("%+v", e)
	}
	// good configurations, normalized
	d, err := f.s.SaveDashboard(f.ctx, f.ana, f.casa.ID, SaveDashboardInput{Name: " Money ", Description: "d", Views: []View{
		{Title: "t1", Kind: ViewTable, Filter: Filter{Collection: "elsewhere", Types: []string{"expense"}}},
		{Title: "t2", Kind: ViewMetric, Filter: Filter{Types: []string{"expense", "debt"}}, Field: "ignored", GroupBy: "ignored"},
		{Title: "t3", Kind: ViewBreakdown, Op: "avg", Field: "amount", GroupBy: "month", Filter: exp, Width: WidthHalf},
		{Title: "t4", Kind: ViewBreakdown, GroupBy: "tag"},
		{Title: "t5", Kind: ViewList, Limit: 3, Columns: []string{"junk"}},
	}})
	mustOK(t, err)
	v := d.Views
	if d.Name != "Money" || v[0].Width != WidthFull || v[0].Limit != 20 || strings.Join(v[0].Columns, ",") != "title,type,date" || v[0].Filter.Collection != "" ||
		v[1].Op != "count" || v[1].Field != "" || v[1].GroupBy != "" || v[2].Width != WidthHalf || v[4].Limit != 3 || v[4].Columns != nil {
		t.Fatalf("%+v", v)
	}
	// 24 views max
	many := make([]View, 25)
	for i := range many {
		many[i] = View{Title: "v", Kind: ViewList}
	}
	fieldErr(t, save(many...), "views")
	_, err = f.s.SaveDashboard(f.ctx, f.ana, f.casa.ID, SaveDashboardInput{Name: "ok", Views: many[:24]})
	mustOK(t, err)
	_, err = f.s.SaveDashboard(f.ctx, f.ana, f.casa.ID, SaveDashboardInput{Name: ""})
	fieldErr(t, err, "name")
}

func TestDashboardCRUDAndAccess(t *testing.T) {
	f := newFixture(t)
	d, err := f.s.SaveDashboard(f.ctx, f.luis, f.casa.ID, SaveDashboardInput{Name: "Kids", Views: []View{{Title: "n", Kind: ViewList}}})
	mustOK(t, err)
	if d.CreatedBy != f.luisUser.ID || d.Position != 1 {
		t.Fatalf("%+v", d)
	}
	r, err := f.s.SaveDashboard(f.ctx, f.ana, f.casa.ID, SaveDashboardInput{ID: d.ID, Name: "Kids 2", Views: []View{{Title: "a", Kind: ViewList}, {Title: "b", Kind: ViewList}}})
	mustOK(t, err)
	if r.ID != d.ID || r.Name != "Kids 2" || len(r.Views) != 2 || r.CreatedBy != f.luisUser.ID {
		t.Fatalf("replace: %+v", r)
	}
	ds, err := f.s.ListDashboards(f.ctx, f.eve, f.casa.ID)
	mustKind(t, err, NotFound)
	ds, err = f.s.ListDashboards(f.ctx, f.ana, f.casa.ID)
	mustOK(t, err)
	if len(ds) != 2 || ds[0].Name != "Overview" || ds[1].ID != d.ID {
		t.Fatalf("%+v", ds)
	}
	// outsiders: NotFound everywhere; read tokens: can read, not write
	_, err = f.s.GetDashboard(f.ctx, f.eve, d.ID)
	mustKind(t, err, NotFound)
	_, err = f.s.ComputeDashboard(f.ctx, f.eve, d.ID, Overrides{})
	mustKind(t, err, NotFound)
	mustKind(t, f.s.DeleteDashboard(f.ctx, f.eve, d.ID), NotFound)
	ro := f.tokenActor(f.ana, "ro", ScopeRead)
	_, err = f.s.GetDashboard(f.ctx, ro, d.ID)
	mustOK(t, err)
	_, err = f.s.SaveDashboard(f.ctx, ro, f.casa.ID, SaveDashboardInput{Name: "x"})
	mustKind(t, err, Forbidden)
	mustKind(t, f.s.DeleteDashboard(f.ctx, ro, d.ID), Forbidden)
	// replacing an id from another collection is refused
	other, err := f.s.CreateCollection(f.ctx, f.ana, CreateCollectionInput{Name: "Other"})
	mustOK(t, err)
	_, err = f.s.SaveDashboard(f.ctx, f.ana, other.ID, SaveDashboardInput{ID: d.ID, Name: "hijack"})
	mustKind(t, err, NotFound)
	_, err = f.s.GetDashboard(f.ctx, f.ana, "nope")
	mustKind(t, err, NotFound)

	mustOK(t, f.s.DeleteDashboard(f.ctx, f.luis, d.ID))
	_, err = f.s.GetDashboard(f.ctx, f.ana, d.ID)
	mustKind(t, err, NotFound)
}

func TestSingleViewErrorDoesNotCrashDashboard(t *testing.T) {
	f := newFixture(t)
	d, err := f.s.SaveDashboard(f.ctx, f.ana, f.casa.ID, SaveDashboardInput{Name: "Mixed", Views: []View{
		{Title: "goals", Kind: ViewList, Filter: Filter{Types: []string{"goal"}}},
		{Title: "ok", Kind: ViewMetric, Op: "sum", Field: "amount", Filter: Filter{Types: []string{"expense"}}},
	}})
	mustOK(t, err)
	// the type used by the first view disappears later; the view now fails but the other still renders
	mustOK(t, f.s.DeleteType(f.ctx, f.ana, f.casa.ID, "goal"))
	res, err := f.s.ComputeDashboard(f.ctx, f.ana, d.ID, Overrides{})
	mustOK(t, err)
	if !strings.Contains(res.Views[0].Error, "goal") || !strings.Contains(res.Views[0].Error, "expense") || res.Views[1].Error != "" {
		t.Fatalf("%+v", res.Views)
	}
}
