package core

import (
	"reflect"
	"strings"
	"testing"
)

func TestAgentWritesExpense(t *testing.T) {
	f := newFixture(t)
	e := f.add(f.ana, CreateEntryInput{Type: "expense", Title: "Supermarket", Tags: []string{"Weekly ", "weekly", " ", "Food"},
		Data: map[string]any{"amount": 82.4, "category": "groceries", "spent_on": "2026-12-05"}})
	if !reflect.DeepEqual(e.Tags, []string{"weekly", "food"}) || e.Data["amount"] != 82.4 {
		t.Fatalf("%+v", e)
	}
	if got := e.At.In(f.casa.Location()).Format("2006-01-02 15:04"); got != "2026-12-05 00:00" {
		t.Fatalf("at %s", got)
	}
	if e.Type != "expense" || e.TypeName != "Expense" || e.TypeIcon != "💸" || e.AuthorName != "Ana" || e.CreatedVia != "web" || e.AttachmentCount != 0 {
		t.Fatalf("%+v", e)
	}
}

func TestEntryContentLimits(t *testing.T) {
	f := newFixture(t)
	create := func(in CreateEntryInput) error {
		in.Type = "note"
		_, err := f.s.CreateEntry(f.ctx, f.ana, f.casa.ID, in)
		return err
	}
	fieldErr(t, create(CreateEntryInput{}), "title")
	fieldErr(t, create(CreateEntryInput{Title: "  ", Body: " \n"}), "title")
	mustOK(t, create(CreateEntryInput{Body: "just a body"}))
	mustOK(t, create(CreateEntryInput{Title: strings.Repeat("é", 300)}))
	fieldErr(t, create(CreateEntryInput{Title: strings.Repeat("é", 301)}), "title")
	fieldErr(t, create(CreateEntryInput{Body: strings.Repeat("x", 100001)}), "body")
	mustOK(t, create(CreateEntryInput{Body: strings.Repeat("x", 100000)}))
	many := make([]string, 33)
	for i := range many {
		many[i] = string(rune('a'+i%26)) + string(rune('a'+i/26))
	}
	fieldErr(t, create(CreateEntryInput{Title: "t", Tags: many}), "tags")
	mustOK(t, create(CreateEntryInput{Title: "t", Tags: many[:32]}))
	fieldErr(t, create(CreateEntryInput{Title: "t", Tags: []string{strings.Repeat("a", 65)}}), "tags")
	err := create(CreateEntryInput{Title: "t", Tags: []string{strings.Repeat("a", 64)}})
	mustOK(t, err)

	// unknown or missing type lists the keys
	_, err = f.s.CreateEntry(f.ctx, f.ana, f.casa.ID, CreateEntryInput{Type: "recipe", Title: "x"})
	if msg := fieldErr(t, err, "type"); !strings.Contains(msg, "expense") || !strings.Contains(msg, "note") {
		t.Fatal(msg)
	}
	_, err = f.s.CreateEntry(f.ctx, f.ana, f.casa.ID, CreateEntryInput{Title: "x"})
	fieldErr(t, err, "type")
}

func TestAttributionViaToken(t *testing.T) {
	f := newFixture(t)
	grok := f.tokenActor(f.luis, "Grok on phone", ScopeWrite)
	e := f.add(grok, CreateEntryInput{Type: "reminder", Title: "Pay rent", Data: map[string]any{"remind_at": "2026-12-20T09:00"}})
	if e.CreatedBy != f.luisUser.ID || e.AuthorName != "Luis" || e.CreatedVia != "Grok on phone" || e.TokenID != grok.TokenID || e.UpdatedBy != f.luisUser.ID {
		t.Fatalf("%+v", e)
	}
	// Ana sees it, then updates it from the web
	got, err := f.s.GetEntry(f.ctx, f.ana, e.ID)
	mustOK(t, err)
	if got.AuthorName != "Luis" || got.CreatedVia != "Grok on phone" {
		t.Fatalf("%+v", got)
	}
	u, err := f.s.UpdateEntry(f.ctx, f.ana, e.ID, UpdateEntryInput{Data: map[string]any{"done": true}})
	mustOK(t, err)
	if u.UpdatedBy != f.anaUser.ID || u.UpdatedByName != "Ana" || u.CreatedBy != f.luisUser.ID || u.CreatedVia != "Grok on phone" || !u.UpdatedAt.After(u.CreatedAt) {
		t.Fatalf("%+v", u)
	}
	// attribution survives token revocation
	mustOK(t, f.s.RevokeToken(f.ctx, f.luis, grok.TokenID))
	got, _ = f.s.GetEntry(f.ctx, f.ana, e.ID)
	if got.CreatedVia != "Grok on phone" {
		t.Fatal(got.CreatedVia)
	}
	// read-only tokens cannot write
	ro := f.tokenActor(f.ana, "viewer", ScopeRead)
	_, err = f.s.CreateEntry(f.ctx, ro, f.casa.ID, CreateEntryInput{Type: "note", Title: "x"})
	mustKind(t, err, Forbidden)
	_, err = f.s.UpdateEntry(f.ctx, ro, e.ID, UpdateEntryInput{Title: ptr("x")})
	mustKind(t, err, Forbidden)
	mustKind(t, f.s.DeleteEntry(f.ctx, ro, e.ID), Forbidden)
	_, err = f.s.GetEntry(f.ctx, ro, e.ID)
	mustOK(t, err)
}

func TestPartialUpdateAndLifecycle(t *testing.T) {
	f := newFixture(t)
	e := f.add(f.ana, CreateEntryInput{Type: "reminder", Title: "Dentist", Body: "bring card", Tags: []string{"health"},
		Data: map[string]any{"remind_at": "2026-12-09T10:00", "done": false}})
	u, err := f.s.UpdateEntry(f.ctx, f.luis, e.ID, UpdateEntryInput{Data: map[string]any{"done": true}})
	mustOK(t, err)
	if u.Data["done"] != true || u.Data["remind_at"] != e.Data["remind_at"] || u.Title != "Dentist" || u.Body != "bring card" ||
		!reflect.DeepEqual(u.Tags, []string{"health"}) || !u.At.Equal(e.At) {
		t.Fatalf("%+v", u)
	}
	// null clears an optional field, required fields cannot be cleared
	u, err = f.s.UpdateEntry(f.ctx, f.luis, e.ID, UpdateEntryInput{Data: map[string]any{"done": nil}})
	mustOK(t, err)
	if _, has := u.Data["done"]; has {
		t.Fatal("done should be cleared")
	}
	_, err = f.s.UpdateEntry(f.ctx, f.luis, e.ID, UpdateEntryInput{Data: map[string]any{"remind_at": nil}})
	fieldErr(t, err, "remind_at")
	// changing the date field moves the primary date
	u, err = f.s.UpdateEntry(f.ctx, f.luis, e.ID, UpdateEntryInput{Data: map[string]any{"remind_at": "2026-12-11T08:15"}})
	mustOK(t, err)
	if got := u.At.In(f.casa.Location()).Format("2006-01-02 15:04"); got != "2026-12-11 08:15" {
		t.Fatal(got)
	}
	// date convenience, tags replace, emptying everything is refused
	u, err = f.s.UpdateEntry(f.ctx, f.luis, e.ID, UpdateEntryInput{Date: ptr("2026-12-12T07:00"), Tags: &[]string{" A ", "b"}})
	mustOK(t, err)
	if u.Data["remind_at"] != "2026-12-12T07:00:00+01:00" || !reflect.DeepEqual(u.Tags, []string{"a", "b"}) {
		t.Fatalf("%+v", u)
	}
	_, err = f.s.UpdateEntry(f.ctx, f.luis, e.ID, UpdateEntryInput{Title: ptr(""), Body: ptr("")})
	fieldErr(t, err, "title")

	// delete: gone by id and from search
	mustOK(t, f.s.DeleteEntry(f.ctx, f.luis, e.ID))
	_, err = f.s.GetEntry(f.ctx, f.luis, e.ID)
	mustKind(t, err, NotFound)
	mustKind(t, f.s.DeleteEntry(f.ctx, f.luis, e.ID), NotFound)
}

func TestChangeTypeWithinCollection(t *testing.T) {
	f := newFixture(t)
	e := f.add(f.ana, CreateEntryInput{Type: "note", Title: "Buy milk 3.20"})
	// moving to expense requires the required amount
	_, err := f.s.UpdateEntry(f.ctx, f.ana, e.ID, UpdateEntryInput{Type: ptr("expense")})
	fieldErr(t, err, "amount")
	u, err := f.s.UpdateEntry(f.ctx, f.ana, e.ID, UpdateEntryInput{Type: ptr("Expense"), Data: map[string]any{"amount": "3.2", "spent_on": "2026-12-01"}})
	mustOK(t, err)
	if u.Type != "expense" || u.Data["amount"] != 3.2 || u.At.In(f.casa.Location()).Format("2006-01-02") != "2026-12-01" {
		t.Fatalf("%+v", u)
	}
	_, err = f.s.UpdateEntry(f.ctx, f.ana, e.ID, UpdateEntryInput{Type: ptr("nonsense")})
	fieldErr(t, err, "type")
	// values that belong to the old type are retained when changing type
	u, err = f.s.UpdateEntry(f.ctx, f.ana, e.ID, UpdateEntryInput{Type: ptr("note")})
	mustOK(t, err)
	if u.Data["amount"] != 3.2 {
		t.Fatalf("data retained: %+v", u.Data)
	}
}

func TestEntryAccessControl(t *testing.T) {
	f := newFixture(t)
	e := f.add(f.ana, CreateEntryInput{Type: "note", Title: "secret"})
	_, err := f.s.GetEntry(f.ctx, f.eve, e.ID)
	mustKind(t, err, NotFound)
	_, err = f.s.UpdateEntry(f.ctx, f.eve, e.ID, UpdateEntryInput{Title: ptr("x")})
	mustKind(t, err, NotFound)
	mustKind(t, f.s.DeleteEntry(f.ctx, f.eve, e.ID), NotFound)
	_, err = f.s.CreateEntry(f.ctx, f.eve, f.casa.ID, CreateEntryInput{Type: "note", Title: "x"})
	mustKind(t, err, NotFound)
	for _, bad := range []string{"", "nope", "00000000-0000-0000-0000-000000000000", e.ID + "x"} {
		_, err = f.s.GetEntry(f.ctx, f.ana, bad)
		mustKind(t, err, NotFound)
	}
	// viewer role cannot write
	vU, v := newUser(t, f.s, "Vic")
	_ = vU
	_, code, err := f.s.CreateInvite(f.ctx, f.ana, f.casa.ID, RoleViewer)
	mustOK(t, err)
	_, err = f.s.AcceptInvite(f.ctx, v, code)
	mustOK(t, err)
	_, err = f.s.GetEntry(f.ctx, v, e.ID)
	mustOK(t, err)
	_, err = f.s.UpdateEntry(f.ctx, v, e.ID, UpdateEntryInput{Title: ptr("x")})
	mustKind(t, err, Forbidden)
	_, err = f.s.CreateEntry(f.ctx, v, f.casa.ID, CreateEntryInput{Type: "note", Title: "x"})
	mustKind(t, err, Forbidden)
}
