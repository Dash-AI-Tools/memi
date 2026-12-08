package core

import (
	"strings"
	"testing"
)

func TestAnnotations(t *testing.T) {
	f := newFixture(t)
	claude := f.tokenActor(f.luis, "Claude", ScopeWrite)
	reader := f.tokenActor(f.luis, "Reader", ScopeRead)
	e := f.add(f.ana, CreateEntryInput{Type: "note", Title: "Dentist"})

	a1, err := f.s.AddAnnotation(f.ctx, claude, e.ID, "  Called, moved to Friday ")
	mustOK(t, err)
	a2, err := f.s.AddAnnotation(f.ctx, claude, e.ID, "Confirmed by email")
	mustOK(t, err)
	_, err = f.s.AddAnnotation(f.ctx, f.ana, e.ID, "Thanks")
	mustOK(t, err)
	if a1.Text != "Called, moved to Friday" || a1.AuthorName != "Luis" || a1.CreatedVia != "Claude" || a1.TokenID != claude.TokenID {
		t.Fatalf("annotation %+v", a1)
	}
	list, err := f.s.ListAnnotations(f.ctx, f.ana, e.ID)
	mustOK(t, err)
	if len(list) != 3 || list[0].ID != a1.ID || list[1].ID != a2.ID || list[2].CreatedVia != "web" {
		t.Fatalf("list %+v", list)
	}
	got, err := f.s.GetEntry(f.ctx, f.ana, e.ID)
	mustOK(t, err)
	if got.AnnotationCount != 3 {
		t.Fatalf("count %d", got.AnnotationCount)
	}

	// Validation and permissions.
	_, err = f.s.AddAnnotation(f.ctx, claude, e.ID, "   ")
	fieldErr(t, err, "text")
	_, err = f.s.AddAnnotation(f.ctx, claude, e.ID, strings.Repeat("x", maxAnnotationLen+1))
	fieldErr(t, err, "text")
	_, err = f.s.AddAnnotation(f.ctx, reader, e.ID, "nope")
	mustKind(t, err, Forbidden)
	_, err = f.s.AddAnnotation(f.ctx, f.eve, e.ID, "nope")
	mustKind(t, err, NotFound)
	mustOK(t, f.s.SetMemberRole(f.ctx, f.ana, f.casa.ID, f.luisUser.ID, RoleViewer))
	_, err = f.s.AddAnnotation(f.ctx, f.luis, e.ID, "nope")
	mustKind(t, err, Forbidden)
	mustOK(t, f.s.SetMemberRole(f.ctx, f.ana, f.casa.ID, f.luisUser.ID, RoleEditor))

	// Ana (owner) may delete Luis's note; Luis may delete his own via web, but not Ana's.
	mustKind(t, f.s.DeleteAnnotation(f.ctx, f.luis, list[2].ID), Forbidden)
	mustOK(t, f.s.DeleteAnnotation(f.ctx, f.luis, a2.ID))
	mustOK(t, f.s.DeleteAnnotation(f.ctx, f.ana, a1.ID))
	mustKind(t, f.s.DeleteAnnotation(f.ctx, f.ana, a1.ID), NotFound)
	mustKind(t, f.s.DeleteAnnotation(f.ctx, f.eve, list[2].ID), NotFound)
	mustKind(t, f.s.DeleteAnnotation(f.ctx, reader, list[2].ID), Forbidden)
	mustKind(t, f.s.DeleteAnnotation(f.ctx, f.ana, "not-a-uuid"), NotFound)

	// Deleting the entry removes its notes.
	mustOK(t, f.s.DeleteEntry(f.ctx, f.ana, e.ID))
	var n int
	mustOK(t, f.s.pool.QueryRow(f.ctx, `SELECT count(*) FROM entry_annotations`).Scan(&n))
	if n != 0 {
		t.Fatalf("%d annotations left", n)
	}
}

func TestAnnotationLimit(t *testing.T) {
	f := newFixture(t)
	e := f.add(f.ana, CreateEntryInput{Type: "note", Title: "busy"})
	_, err := f.s.pool.Exec(f.ctx, `INSERT INTO entry_annotations (entry_id, collection_id, body, created_by)
		SELECT $1, $2, 'n' || g, $3 FROM generate_series(1, $4) g`, e.ID, f.casa.ID, f.anaUser.ID, maxAnnotationsPerEntry)
	mustOK(t, err)
	_, err = f.s.AddAnnotation(f.ctx, f.ana, e.ID, "one more")
	if msg := fieldErr(t, err, "text"); !strings.Contains(msg, "limit") {
		t.Fatalf("limit: %s", msg)
	}
}
