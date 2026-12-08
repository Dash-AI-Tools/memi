package core

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestCoercionPerKind(t *testing.T) {
	f := newFixture(t)
	_, err := f.s.CreateType(f.ctx, f.ana, f.casa.ID, TypeInput{Key: "kinds", Name: "Kinds", Fields: []FieldDef{
		{Key: "txt", Kind: KindText}, {Key: "long", Kind: KindLongText}, {Key: "num", Kind: KindNumber}, {Key: "mon", Kind: KindMoney},
		{Key: "day", Kind: KindDate}, {Key: "when", Kind: KindDateTime}, {Key: "flag", Kind: KindBoolean},
		{Key: "sel", Kind: KindSelect, Options: []string{"Red", "green"}}, {Key: "multi", Kind: KindMultiSelect, Options: []string{"a", "b", "c"}},
		{Key: "who", Kind: KindPerson}, {Key: "link", Kind: KindURL},
	}})
	mustOK(t, err)

	ok := []struct {
		name  string
		field string
		in    any
		want  any
	}{
		{"text", "txt", "  hello ", "hello"},
		{"text number", "txt", 5.0, "5"},
		{"number float", "num", 3.5, 3.5},
		{"number string", "num", " 42.50 ", 42.5},
		{"number exp", "num", "1e2", 100.0},
		{"money string", "mon", "42.50", 42.5},
		{"money neg", "mon", "-7", -7.0},
		{"date", "day", "2026-12-05", "2026-12-05"},
		{"datetime offset", "when", "2026-12-05T18:30:00+00:00", "2026-12-05T19:30:00+01:00"},
		{"datetime Z", "when", "2026-12-05T18:30:00Z", "2026-12-05T19:30:00+01:00"},
		{"datetime local", "when", "2026-12-05T18:30", "2026-12-05T18:30:00+01:00"},
		{"datetime summer local", "when", "2026-07-05 18:30", "2026-07-05T18:30:00+02:00"},
		{"datetime date only", "when", "2026-12-05", "2026-12-05T00:00:00+01:00"},
		{"bool", "flag", true, true},
		{"bool false kept", "flag", false, false},
		{"bool string", "flag", "Yes", true},
		{"select case", "sel", "red", "Red"},
		{"multi list", "multi", []any{"A", "c", "a"}, []string{"a", "c"}},
		{"multi csv", "multi", "b, c", []string{"b", "c"}},
		{"person me", "who", "me", f.anaUser.ID},
		{"person email", "who", strings.ToUpper(f.luisUser.Email), f.luisUser.ID},
		{"person name", "who", "luis", f.luisUser.ID},
		{"person id", "who", f.luisUser.ID, f.luisUser.ID},
		{"url", "link", "https://example.com/a?b=1", "https://example.com/a?b=1"},
	}
	for _, c := range ok {
		e, err := f.s.CreateEntry(f.ctx, f.ana, f.casa.ID, CreateEntryInput{Type: "kinds", Title: c.name, Data: map[string]any{c.field: c.in}})
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got := e.Data[c.field]; !reflect.DeepEqual(got, c.want) && !reflect.DeepEqual(normSlice(got), c.want) {
			t.Errorf("%s: stored %#v want %#v", c.name, got, c.want)
		}
	}

	bad := []struct {
		name, field string
		in          any
		contains    string
	}{
		{"number text", "num", "abc", "must be a number"},
		{"number symbol", "mon", "$5", "must be a number"},
		{"number thousands", "mon", "1,000", "must be a number"},
		{"date format", "day", "05/12/2026", "YYYY-MM-DD"},
		{"date invalid", "day", "2026-02-30", "YYYY-MM-DD"},
		{"datetime", "when", "tomorrow", "RFC 3339"},
		{"bool", "flag", "maybe", "true or false"},
		{"select", "sel", "blue", "Red, green"},
		{"multi", "multi", []any{"a", "z"}, "a, b, c"},
		{"person unknown", "who", "Zed", "Members:"},
		{"person outsider email", "who", "eve@example.com", "Members:"},
		{"url scheme", "link", "javascript:alert(1)", "http(s)"},
		{"url bare", "link", "example.com", "http(s)"},
		{"text too long", "txt", strings.Repeat("x", 1001), "at most 1000"},
		{"unknown key", "nope", "x", "valid fields:"},
	}
	for _, c := range bad {
		_, err := f.s.CreateEntry(f.ctx, f.ana, f.casa.ID, CreateEntryInput{Type: "kinds", Title: c.name, Data: map[string]any{c.field: c.in}})
		msg := fieldErr(t, err, c.field)
		if !strings.Contains(msg, c.contains) {
			t.Errorf("%s: message %q should contain %q", c.name, msg, c.contains)
		}
	}
}

func normSlice(v any) any {
	if s, ok := v.([]any); ok {
		out := make([]string, len(s))
		for i, x := range s {
			out[i], _ = x.(string)
		}
		return out
	}
	return v
}

func TestPersonAmbiguousName(t *testing.T) {
	f := newFixture(t)
	other, otherA := newUser(t, f.s, "Luis")
	_, code, err := f.s.CreateInvite(f.ctx, f.ana, f.casa.ID, RoleViewer)
	mustOK(t, err)
	_, err = f.s.AcceptInvite(f.ctx, otherA, code)
	mustOK(t, err)
	_, err = f.s.CreateEntry(f.ctx, f.ana, f.casa.ID, CreateEntryInput{Type: "expense", Title: "x", Data: map[string]any{"amount": 1, "paid_by": "Luis"}})
	msg := fieldErr(t, err, "paid_by")
	if !strings.Contains(msg, other.Email) || !strings.Contains(msg, f.luisUser.Email) {
		t.Fatalf("should list emails: %s", msg)
	}
	e, err := f.s.CreateEntry(f.ctx, f.ana, f.casa.ID, CreateEntryInput{Type: "expense", Title: "x", Data: map[string]any{"amount": 1, "paid_by": other.Email}})
	mustOK(t, err)
	if e.Data["paid_by"] != other.ID || e.People[other.ID] != "Luis" {
		t.Fatalf("%+v %+v", e.Data, e.People)
	}
}

func TestRequiredAndNumericCoercion(t *testing.T) {
	f := newFixture(t)
	_, err := f.s.CreateEntry(f.ctx, f.ana, f.casa.ID, CreateEntryInput{Type: "expense", Title: "Supermarket"})
	if msg := fieldErr(t, err, "amount"); msg != "is required" {
		t.Fatal(msg)
	}
	e := f.add(f.ana, CreateEntryInput{Type: "expense", Title: "Supermarket", Data: map[string]any{"amount": "42.50", "category": "Groceries"}})
	if e.Data["amount"] != 42.5 || e.Data["category"] != "groceries" {
		t.Fatalf("%+v", e.Data)
	}
	// several problems are all reported at once
	_, err = f.s.CreateEntry(f.ctx, f.ana, f.casa.ID, CreateEntryInput{Type: "expense", Title: "x", Data: map[string]any{"category": "yacht", "bogus": 1}})
	fieldErr(t, err, "amount")
	fieldErr(t, err, "category")
	fieldErr(t, err, "bogus")
	ae, _ := AsError(err)
	if !strings.Contains(ae.Fields["category"], "groceries, housing") {
		t.Fatalf("options should be listed: %s", ae.Fields["category"])
	}
}

func TestPrimaryDateDerivation(t *testing.T) {
	f := newFixture(t)
	loc := f.casa.Location()
	f.at("2026-12-07 09:00")
	local := func(e *Entry) string { return e.At.In(loc).Format("2006-01-02 15:04") }

	// date field value wins (date -> local midnight)
	e := f.add(f.ana, CreateEntryInput{Type: "expense", Title: "s", Data: map[string]any{"amount": 1, "spent_on": "2026-12-05"}})
	if local(e) != "2026-12-05 00:00" {
		t.Fatalf("at %s", local(e))
	}
	// no date value: creation time
	e = f.add(f.ana, CreateEntryInput{Type: "expense", Title: "s", Data: map[string]any{"amount": 1}})
	if local(e) != "2026-12-07 09:00" {
		t.Fatalf("at %s", local(e))
	}
	// "date" convenience writes into the date field
	e = f.add(f.ana, CreateEntryInput{Type: "expense", Title: "s", Date: "2026-11-30", Data: map[string]any{"amount": 1}})
	if e.Data["spent_on"] != "2026-11-30" || local(e) != "2026-11-30 00:00" {
		t.Fatalf("%v %s", e.Data, local(e))
	}
	// explicit data beats the convenience
	e = f.add(f.ana, CreateEntryInput{Type: "expense", Title: "s", Date: "2026-11-30", Data: map[string]any{"amount": 1, "spent_on": "2026-11-01"}})
	if e.Data["spent_on"] != "2026-11-01" {
		t.Fatal(e.Data)
	}
	// types without a date field: convenience sets `at`
	e = f.add(f.ana, CreateEntryInput{Type: "note", Title: "old", Date: "2026-01-15T08:00:00Z"})
	if !e.At.Equal(time.Date(2026, 1, 15, 8, 0, 0, 0, time.UTC)) {
		t.Fatalf("at %v", e.At)
	}
	e = f.add(f.ana, CreateEntryInput{Type: "note", Title: "old", Date: "2026-01-15"})
	if local(e) != "2026-01-15 00:00" {
		t.Fatalf("at %s", local(e))
	}
	_, err := f.s.CreateEntry(f.ctx, f.ana, f.casa.ID, CreateEntryInput{Type: "note", Title: "bad", Date: "soon"})
	fieldErr(t, err, "date")
	// datetime offset-less is interpreted in the collection tz (summer time)
	e = f.add(f.ana, CreateEntryInput{Type: "event", Title: "bbq", Data: map[string]any{"starts_at": "2026-07-04T20:00"}})
	if !e.At.Equal(time.Date(2026, 7, 4, 18, 0, 0, 0, time.UTC)) {
		t.Fatalf("at %v", e.At)
	}
}
