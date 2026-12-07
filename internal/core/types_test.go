package core

import (
	"strings"
	"testing"
)

func TestCreateCustomType(t *testing.T) {
	f := newFixture(t)
	typ, err := f.s.CreateType(f.ctx, f.luis, f.casa.ID, TypeInput{
		Key: "pet_vet", Name: "Vet visit", Icon: "🐶", DateField: "visit_at",
		Fields: []FieldDef{
			{Key: "pet", Kind: KindText, Required: true},
			{Key: "cost", Kind: KindMoney, Currency: "usd"},
			{Key: "visit_at", Label: "Visit", Kind: KindDateTime},
		},
	})
	mustOK(t, err)
	if typ.Key != "pet_vet" || typ.DateField != "visit_at" || typ.Fields[0].Label != "Pet" || typ.Fields[1].Currency != "USD" || typ.Position != 7 {
		t.Fatalf("%+v", typ)
	}
	list, err := f.s.ListTypes(f.ctx, f.ana, f.casa.ID)
	mustOK(t, err)
	if len(list) != 8 || list[7].Key != "pet_vet" {
		t.Fatalf("types: %d", len(list))
	}
	// the type is local to the collection
	personal, err := f.s.ResolveCollection(f.ctx, f.ana, "")
	mustOK(t, err)
	_, err = f.s.GetType(f.ctx, f.ana, personal.ID, "pet_vet")
	mustKind(t, err, NotFound)
	// entries take their primary date from the date field
	e := f.add(f.ana, CreateEntryInput{Type: "pet_vet", Title: "Checkup", Data: map[string]any{"pet": "Luna", "visit_at": "2026-12-10T10:30"}})
	if got := e.At.In(f.casa.Location()).Format("2006-01-02 15:04"); got != "2026-12-10 10:30" {
		t.Fatalf("at %s", got)
	}
}

func TestTypeValidation(t *testing.T) {
	f := newFixture(t)
	bad := map[string]struct {
		in  TypeInput
		key string
	}{
		"bad key":            {TypeInput{Key: "Vet Visit!", Name: "x"}, "key"},
		"digit first":        {TypeInput{Key: "1abc", Name: "x"}, "key"},
		"long key":           {TypeInput{Key: strings.Repeat("a", 33), Name: "x"}, "key"},
		"no name":            {TypeInput{Key: "ok"}, "name"},
		"bad field key":      {TypeInput{Key: "ok", Name: "x", Fields: []FieldDef{{Key: "Bad Key", Kind: KindText}}}, "fields[0].key"},
		"dup field":          {TypeInput{Key: "ok", Name: "x", Fields: []FieldDef{{Key: "a", Kind: KindText}, {Key: "a", Kind: KindNumber}}}, "fields.a"},
		"bad kind":           {TypeInput{Key: "ok", Name: "x", Fields: []FieldDef{{Key: "a", Kind: "color"}}}, "fields.a.kind"},
		"select no opts":     {TypeInput{Key: "ok", Name: "x", Fields: []FieldDef{{Key: "a", Kind: KindSelect}}}, "fields.a.options"},
		"dup option":         {TypeInput{Key: "ok", Name: "x", Fields: []FieldDef{{Key: "a", Kind: KindSelect, Options: []string{"x", "X"}}}}, "fields.a.options"},
		"opts on text":       {TypeInput{Key: "ok", Name: "x", Fields: []FieldDef{{Key: "a", Kind: KindText, Options: []string{"x"}}}}, "fields.a.options"},
		"bad currency":       {TypeInput{Key: "ok", Name: "x", Fields: []FieldDef{{Key: "a", Kind: KindMoney, Currency: "euros"}}}, "fields.a.currency"},
		"currency kind":      {TypeInput{Key: "ok", Name: "x", Fields: []FieldDef{{Key: "a", Kind: KindNumber, Currency: "EUR"}}}, "fields.a.currency"},
		"date_field missing": {TypeInput{Key: "ok", Name: "x", DateField: "nope"}, "date_field"},
		"date_field kind":    {TypeInput{Key: "ok", Name: "x", DateField: "a", Fields: []FieldDef{{Key: "a", Kind: KindText}}}, "date_field"},
		"bad color":          {TypeInput{Key: "ok", Name: "x", Color: "red; drop"}, "color"},
	}
	for name, c := range bad {
		_, err := f.s.CreateType(f.ctx, f.ana, f.casa.ID, c.in)
		if e, ok := AsError(err); !ok || e.Kind != Validation || e.Fields[c.key] == "" {
			t.Errorf("%s: want validation error on %q, got %v", name, c.key, err)
		}
	}
	// duplicate key within the collection
	_, err := f.s.CreateType(f.ctx, f.ana, f.casa.ID, TypeInput{Key: "expense", Name: "Again"})
	fieldErr(t, err, "key")
	// viewers/outsiders
	_, err = f.s.CreateType(f.ctx, f.eve, f.casa.ID, TypeInput{Key: "ok", Name: "x"})
	mustKind(t, err, NotFound)
	ro := f.tokenActor(f.ana, "reader", ScopeRead)
	_, err = f.s.CreateType(f.ctx, ro, f.casa.ID, TypeInput{Key: "ok", Name: "x"})
	mustKind(t, err, Forbidden)
	_, err = f.s.ListTypes(f.ctx, ro, f.casa.ID)
	mustOK(t, err)
}

func TestSaveUpdateDeleteType(t *testing.T) {
	f := newFixture(t)
	in := TypeInput{Key: "book", Name: "Book", Fields: []FieldDef{{Key: "author", Kind: KindText}}}
	a, err := f.s.SaveType(f.ctx, f.ana, f.casa.ID, in)
	mustOK(t, err)
	in.Name = "Books"
	in.Fields = append(in.Fields, FieldDef{Key: "rating", Kind: KindNumber})
	b, err := f.s.SaveType(f.ctx, f.ana, f.casa.ID, in)
	mustOK(t, err)
	if b.ID != a.ID || b.Name != "Books" || len(b.Fields) != 2 || b.Position != a.Position {
		t.Fatalf("save should replace by key: %+v", b)
	}

	name := "Reads"
	fields := []FieldDef{{Key: "author", Kind: KindText}, {Key: "rating", Kind: KindNumber}, {Key: "finished", Kind: KindDate}}
	df := "finished"
	c, err := f.s.UpdateType(f.ctx, f.luis, f.casa.ID, "book", TypeUpdate{Name: &name, Fields: &fields, DateField: &df})
	mustOK(t, err)
	if c.Name != "Reads" || c.DateField != "finished" || len(c.Fields) != 3 {
		t.Fatalf("%+v", c)
	}
	bad := "author"
	_, err = f.s.UpdateType(f.ctx, f.luis, f.casa.ID, "book", TypeUpdate{DateField: &bad})
	fieldErr(t, err, "date_field")
	_, err = f.s.UpdateType(f.ctx, f.luis, f.casa.ID, "nope", TypeUpdate{Name: &name})
	mustKind(t, err, NotFound)

	// deleting an empty type works; a type in use is refused with the count
	mustOK(t, f.s.DeleteType(f.ctx, f.ana, f.casa.ID, "book"))
	_, err = f.s.GetType(f.ctx, f.ana, f.casa.ID, "book")
	mustKind(t, err, NotFound)
	f.add(f.ana, CreateEntryInput{Type: "note", Title: "a"})
	f.add(f.ana, CreateEntryInput{Type: "note", Title: "b"})
	err = f.s.DeleteType(f.ctx, f.ana, f.casa.ID, "note")
	mustKind(t, err, Conflict)
	if !strings.Contains(err.Error(), "2 entries") {
		t.Fatalf("message should include count: %v", err)
	}
	nt, err := f.s.GetType(f.ctx, f.ana, f.casa.ID, "note")
	mustOK(t, err)
	if nt.EntryCount != 2 {
		t.Fatalf("entry count %d", nt.EntryCount)
	}
}

func TestRemovedFieldRetention(t *testing.T) {
	f := newFixture(t)
	e := f.add(f.ana, CreateEntryInput{Type: "event", Title: "Dinner", Data: map[string]any{"starts_at": "2026-12-12T21:00", "location": "Casa Lola"}})
	typ, err := f.s.GetType(f.ctx, f.ana, f.casa.ID, "event")
	mustOK(t, err)
	var kept []FieldDef
	for _, fd := range typ.Fields {
		if fd.Key != "location" {
			kept = append(kept, fd)
		}
	}
	_, err = f.s.UpdateType(f.ctx, f.ana, f.casa.ID, "event", TypeUpdate{Fields: &kept})
	mustOK(t, err)

	// existing data retained, and later edits don't trip over it
	title := "Dinner out"
	u, err := f.s.UpdateEntry(f.ctx, f.ana, e.ID, UpdateEntryInput{Title: &title, Data: map[string]any{"location": "elsewhere"}})
	mustOK(t, err)
	if u.Data["location"] != "Casa Lola" || u.Title != "Dinner out" {
		t.Fatalf("retained value must be untouched: %+v", u.Data)
	}
	// new entries cannot set the removed field
	_, err = f.s.CreateEntry(f.ctx, f.ana, f.casa.ID, CreateEntryInput{Type: "event", Title: "x", Data: map[string]any{"starts_at": "2026-12-12T21:00", "location": "z"}})
	msg := fieldErr(t, err, "location")
	if !strings.Contains(msg, "starts_at") {
		t.Fatalf("message should list valid fields: %s", msg)
	}
}
