package core

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestUpdateEntryClearedDateFallsBackToCreation(t *testing.T) {
	f := newFixture(t)
	e := f.add(f.ana, CreateEntryInput{Type: "task", Title: "x", Data: map[string]any{"due": "2026-12-20"}})
	if e.At.Equal(e.CreatedAt) {
		t.Fatal("setup: due date should differ from creation time")
	}
	e2, err := f.s.UpdateEntry(f.ctx, f.ana, e.ID, UpdateEntryInput{Data: map[string]any{"due": nil}})
	mustOK(t, err)
	if !e2.At.Equal(e2.CreatedAt) {
		t.Fatalf("after clearing the date field, at = %v, want creation time %v", e2.At, e2.CreatedAt)
	}
	// Changing to a type without a date field also drops the old type's date.
	e3 := f.add(f.ana, CreateEntryInput{Type: "task", Title: "y", Data: map[string]any{"due": "2026-12-20"}})
	e4, err := f.s.UpdateEntry(f.ctx, f.ana, e3.ID, UpdateEntryInput{Type: ptr("note")})
	mustOK(t, err)
	if !e4.At.Equal(e4.CreatedAt) {
		t.Fatalf("after changing to a type without date field, at = %v, want %v", e4.At, e4.CreatedAt)
	}
	// An untouched note keeps its explicit date.
	e5 := f.add(f.ana, CreateEntryInput{Type: "note", Title: "z", Date: "2026-01-02"})
	e6, err := f.s.UpdateEntry(f.ctx, f.ana, e5.ID, UpdateEntryInput{Title: ptr("z2")})
	mustOK(t, err)
	if !e6.At.Equal(e5.At) {
		t.Fatalf("explicit date lost: %v vs %v", e6.At, e5.At)
	}
}

func TestUnstorableTextIsValidationNotInternal(t *testing.T) {
	f := newFixture(t)
	_, err := f.s.CreateEntry(f.ctx, f.ana, f.casa.ID, CreateEntryInput{Type: "note", Title: "bad \xff utf8"})
	mustKind(t, err, Validation)
	for _, v := range []string{"a\x00b"} {
		_, err := f.s.CreateEntry(f.ctx, f.ana, f.casa.ID, CreateEntryInput{Type: "note", Title: v})
		mustKind(t, err, Validation)
		if HTTPStatus(err) != 422 {
			t.Fatalf("title %q: status %d", v, HTTPStatus(err))
		}
		_, err = f.s.CreateEntry(f.ctx, f.ana, f.casa.ID, CreateEntryInput{Type: "note", Title: "ok", Tags: []string{v}})
		mustKind(t, err, Validation)
		_, err = f.s.CreateEntry(f.ctx, f.ana, f.casa.ID, CreateEntryInput{Type: "event", Title: "ok",
			Data: map[string]any{"starts_at": "2026-01-01T10:00", "location": v}})
		mustKind(t, err, Validation)
	}
	_, err = f.s.Search(f.ctx, f.ana, Filter{Collection: f.casa.ID, Query: "a\x00"})
	mustKind(t, err, Validation)
}

func TestLoginUnknownEmailCostsAsMuchAsWrongPassword(t *testing.T) {
	s := newTestService(t)
	s.cfg.BcryptCost = 10 // ~50ms per hash; the old cost-4 dummy took ~1ms
	start := time.Now()
	_, err := s.Login(context.Background(), "nobody@example.com", "whatever password")
	mustKind(t, err, Unauthorized)
	if d := time.Since(start); d < 25*time.Millisecond {
		t.Fatalf("unknown-email login took %v; it must spend a full bcrypt comparison", d)
	}
}

func TestLimiterBoundsKeySize(t *testing.T) {
	l := NewLoginLimiter()
	long := strings.Repeat("x", 1<<20)
	for i := 0; i < 10; i++ {
		l.Fail("email:" + long)
	}
	if !l.Blocked("email:" + long) {
		t.Fatal("long key must still be throttled")
	}
	for k := range l.hits {
		if len(k) > 128 {
			t.Fatalf("limiter retained a %d byte key", len(k))
		}
	}
}

func TestChangingTimezoneMovesDateOnlyEntries(t *testing.T) {
	f := newFixture(t)
	d := f.add(f.ana, CreateEntryInput{Type: "task", Title: "due", Data: map[string]any{"due": "2026-12-20"}})
	ev := f.add(f.ana, CreateEntryInput{Type: "event", Title: "dinner", Data: map[string]any{"starts_at": "2026-12-20T21:00:00+01:00"}})
	_, err := f.s.UpdateCollection(f.ctx, f.ana, f.casa.ID, UpdateCollectionInput{Timezone: ptr("America/New_York")})
	mustOK(t, err)
	d2, err := f.s.GetEntry(f.ctx, f.ana, d.ID)
	mustOK(t, err)
	ny, _ := time.LoadLocation("America/New_York")
	if want := time.Date(2026, 12, 20, 0, 0, 0, 0, ny); !d2.At.Equal(want) {
		t.Fatalf("date-only entry at %v, want midnight New York %v", d2.At, want)
	}
	ev2, err := f.s.GetEntry(f.ctx, f.ana, ev.ID)
	mustOK(t, err)
	if !ev2.At.Equal(ev.At) {
		t.Fatalf("datetime entry moved: %v -> %v", ev.At, ev2.At)
	}
	// "today" in the new zone includes the task on its due date.
	f.s.now = func() time.Time { return time.Date(2026, 12, 20, 9, 0, 0, 0, ny) }
	res, err := f.s.Search(f.ctx, f.ana, Filter{Collection: f.casa.ID, Types: []string{"task"}, Range: "today"})
	mustOK(t, err)
	if res.Total != 1 {
		t.Fatalf("today in new timezone found %d tasks, want 1", res.Total)
	}
}
