package core

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Dash-AI-Tools/memi/internal/objectstore/objectstoretest"
)

var pngHeader = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00")

func TestAttachmentLifecycle(t *testing.T) {
	f := newFixture(t)
	e := f.add(f.ana, CreateEntryInput{Type: "expense", Title: "Receipt", Data: map[string]any{"amount": 5}})
	grok := f.tokenActor(f.luis, "grok", ScopeWrite)
	a, err := f.s.AddAttachment(f.ctx, grok, e.ID, "../../etc/receipt.png", "", pngHeader)
	mustOK(t, err)
	if a.Filename != "receipt.png" || a.ContentType != "image/png" || a.SizeBytes != int64(len(pngHeader)) || a.UploadedByName != "Luis" ||
		a.URL != "http://memi.test/files/"+a.ID || a.EntryID != e.ID {
		t.Fatalf("%+v", a)
	}
	got, _ := f.s.GetEntry(f.ctx, f.ana, e.ID)
	if got.AttachmentCount != 1 {
		t.Fatalf("count %d", got.AttachmentCount)
	}
	list, err := f.s.ListAttachments(f.ctx, f.ana, e.ID)
	mustOK(t, err)
	if len(list) != 1 || list[0].ID != a.ID {
		t.Fatalf("%+v", list)
	}
	meta, body, err := f.s.GetAttachmentContent(f.ctx, f.ana, a.ID)
	mustOK(t, err)
	data, _ := io.ReadAll(body)
	_ = body.Close()
	if !bytes.Equal(data, pngHeader) || meta.ContentType != "image/png" {
		t.Fatal("content mismatch")
	}
	// delete: editor required
	ro := f.tokenActor(f.ana, "ro", ScopeRead)
	mustKind(t, f.s.DeleteAttachment(f.ctx, ro, a.ID), Forbidden)
	mustKind(t, f.s.DeleteAttachment(f.ctx, f.eve, a.ID), NotFound)
	mustOK(t, f.s.DeleteAttachment(f.ctx, f.luis, a.ID))
	_, _, err = f.s.GetAttachmentContent(f.ctx, f.ana, a.ID)
	mustKind(t, err, NotFound)
}

func TestAttachmentLimits(t *testing.T) {
	f := newFixture(t)
	f.s.cfg.MaxUploadBytes = 1000
	e := f.add(f.ana, CreateEntryInput{Type: "note", Title: "n"})
	_, err := f.s.AddAttachment(f.ctx, f.ana, e.ID, "big.bin", "", make([]byte, 1001))
	mustKind(t, err, TooLarge)
	if !strings.Contains(err.Error(), "1000") {
		t.Fatalf("message should state the limit: %v", err)
	}
	_, err = f.s.AddAttachment(f.ctx, f.ana, e.ID, "ok.bin", "", make([]byte, 1000))
	mustOK(t, err)
	_, err = f.s.AddAttachment(f.ctx, f.ana, e.ID, "empty.txt", "", nil)
	mustKind(t, err, Validation)
	var n int
	mustOK(t, f.s.pool.QueryRow(context.Background(), `SELECT count(*) FROM attachments WHERE entry_id = $1`, e.ID).Scan(&n))
	if n != 1 {
		t.Fatalf("rejected uploads must store nothing, have %d", n)
	}
	for i := 1; i < 20; i++ {
		_, err = f.s.AddAttachment(f.ctx, f.ana, e.ID, "f.txt", "text/plain", []byte("x"))
		mustOK(t, err)
	}
	_, err = f.s.AddAttachment(f.ctx, f.ana, e.ID, "21st.txt", "text/plain", []byte("x"))
	fieldErr(t, err, "attachments")
}

func TestAttachmentAccessAndCascade(t *testing.T) {
	f := newFixture(t)
	e := f.add(f.ana, CreateEntryInput{Type: "note", Title: "n"})
	a, err := f.s.AddAttachment(f.ctx, f.ana, e.ID, "a.txt", "text/plain", []byte("hello"))
	mustOK(t, err)
	_, _, err = f.s.GetAttachmentContent(f.ctx, f.eve, a.ID)
	mustKind(t, err, NotFound)
	_, err = f.s.ListAttachments(f.ctx, f.eve, e.ID)
	mustKind(t, err, NotFound)
	_, err = f.s.AddAttachment(f.ctx, f.eve, e.ID, "x.txt", "text/plain", []byte("x"))
	mustKind(t, err, NotFound)
	_, _, err = f.s.GetAttachmentContent(f.ctx, f.ana, "not-a-uuid")
	mustKind(t, err, NotFound)
	ro := f.tokenActor(f.ana, "ro", ScopeRead)
	_, err = f.s.AddAttachment(f.ctx, ro, e.ID, "x.txt", "text/plain", []byte("x"))
	mustKind(t, err, Forbidden)
	_, _, err = f.s.GetAttachmentContent(f.ctx, ro, a.ID)
	mustOK(t, err)

	// deleting an entry removes its attachments; so does deleting the collection
	b, _ := f.s.AddAttachment(f.ctx, f.ana, e.ID, "b.txt", "text/plain", []byte("b"))
	mustOK(t, f.s.DeleteEntry(f.ctx, f.ana, e.ID))
	_, _, err = f.s.GetAttachmentContent(f.ctx, f.ana, b.ID)
	mustKind(t, err, NotFound)
	e2 := f.add(f.ana, CreateEntryInput{Type: "note", Title: "n2"})
	c, err := f.s.AddAttachment(f.ctx, f.ana, e2.ID, "c.txt", "text/plain", []byte("c"))
	mustOK(t, err)
	mustOK(t, f.s.DeleteCollection(f.ctx, f.ana, f.casa.ID, "Casa"))
	var n int
	mustOK(t, f.s.pool.QueryRow(f.ctx, `SELECT count(*) FROM attachments WHERE id = ANY($1::uuid[])`, []string{a.ID, b.ID, c.ID}).Scan(&n))
	if n != 0 {
		t.Fatalf("%d attachments survived", n)
	}
}

func TestSanitizeFilenameAndType(t *testing.T) {
	long := strings.Repeat("a", 200) + ".pdf"
	cases := map[string]string{
		"receipt.png":          "receipt.png",
		`C:\Users\me\scan.pdf`: "scan.pdf",
		"../../etc/passwd":     "passwd",
		"we\"ird;na<me>.txt":   "we_ird_na_me_.txt",
		"nul\x00byte\r\n.txt":  "nulbyte.txt",
		"   ":                  "file",
		"..":                   "file",
		".hidden":              "hidden",
		"café menu.pdf":        "café menu.pdf",
	}
	for in, want := range cases {
		if got := sanitizeFilename(in); got != want {
			t.Errorf("sanitize(%q) = %q want %q", in, got, want)
		}
	}
	if got := sanitizeFilename(long); len([]rune(got)) != 120 || !strings.HasSuffix(got, ".pdf") {
		t.Errorf("long name: %d %q", len(got), got[len(got)-8:])
	}
	if got := normalizeContentType("", []byte("<html><body>hi</body></html>")); got != "text/html" {
		t.Error(got)
	}
	if got := normalizeContentType("Image/JPEG; charset=x", nil); got != "image/jpeg" {
		t.Error(got)
	}
	if got := normalizeContentType("garbage", []byte{0, 1, 2, 3}); got != "application/octet-stream" {
		t.Error(got)
	}
	if got := normalizeContentType("application/octet-stream", []byte("%PDF-1.4 ...")); got != "application/pdf" {
		t.Error(got)
	}
}

func withStore(f *fixture) *objectstoretest.Memory {
	st := objectstoretest.New()
	f.s.cfg.Objects = st
	return st
}

func storageKey(t *testing.T, f *fixture, id string) string {
	t.Helper()
	var key *string
	var hasContent bool
	mustOK(t, f.s.pool.QueryRow(f.ctx, `SELECT storage_key, content IS NOT NULL FROM attachments WHERE id = $1`, id).Scan(&key, &hasContent))
	if key == nil {
		if !hasContent {
			t.Fatal("row has neither content nor storage key")
		}
		return ""
	}
	if hasContent {
		t.Fatal("row has both content and storage key")
	}
	return *key
}

func readAll(t *testing.T, f *fixture, actor Actor, id string) []byte {
	t.Helper()
	_, body, err := f.s.GetAttachmentContent(f.ctx, actor, id)
	mustOK(t, err)
	defer body.Close()
	b, err := io.ReadAll(body)
	mustOK(t, err)
	return b
}

func queued(t *testing.T, f *fixture) int {
	t.Helper()
	var n int
	mustOK(t, f.s.pool.QueryRow(f.ctx, `SELECT count(*) FROM attachment_object_deletions`).Scan(&n))
	return n
}

func TestObjectStorageRouting(t *testing.T) {
	f := newFixture(t)
	st := withStore(f)
	e := f.add(f.ana, CreateEntryInput{Type: "note", Title: "n"})
	agent := f.tokenActor(f.ana, "claude", ScopeWrite)

	jpeg := append([]byte("\xff\xd8\xff\xe0"), make([]byte, 32)...)
	img, err := f.s.AddAttachment(f.ctx, agent, e.ID, "photo.jpg", "image/jpeg", jpeg)
	mustOK(t, err)
	key := storageKey(t, f, img.ID)
	if key != "attachments/"+f.casa.ID+"/"+img.ID || st.Len() != 1 || img.SizeBytes != int64(len(jpeg)) ||
		img.URL != "http://memi.test/files/"+img.ID || img.ContentType != "image/jpeg" {
		t.Fatalf("image not stored as an object: key %q, %d objects, %+v", key, st.Len(), img)
	}
	if !bytes.Equal(readAll(t, f, f.luis, img.ID), jpeg) {
		t.Fatal("object content mismatch")
	}
	// Sniffed type counts too.
	sniffed, err := f.s.AddAttachment(f.ctx, f.ana, e.ID, "scan", "", pngHeader)
	mustOK(t, err)
	if storageKey(t, f, sniffed.ID) == "" {
		t.Error("sniffed PNG stayed in PostgreSQL")
	}
	for _, c := range []struct{ name, ct string }{{"r.pdf", "application/pdf"}, {"logo.svg", "image/svg+xml"}, {"a.txt", "text/plain"}} {
		a, err := f.s.AddAttachment(f.ctx, f.ana, e.ID, c.name, c.ct, []byte("<svg></svg> %PDF text"))
		mustOK(t, err)
		if storageKey(t, f, a.ID) != "" {
			t.Errorf("%s went to object storage", c.ct)
		}
	}
	if st.Len() != 2 {
		t.Fatalf("objects = %d", st.Len())
	}

	// Without a store, images stay in PostgreSQL.
	f.s.cfg.Objects = nil
	pg, err := f.s.AddAttachment(f.ctx, f.ana, e.ID, "p.png", "image/png", pngHeader)
	mustOK(t, err)
	if storageKey(t, f, pg.ID) != "" {
		t.Error("image stored as object without a store")
	}
}

func TestObjectStorageRejectsBeforeWriting(t *testing.T) {
	f := newFixture(t)
	st := withStore(f)
	f.s.cfg.MaxUploadBytes = 100
	e := f.add(f.ana, CreateEntryInput{Type: "note", Title: "n"})
	_, err := f.s.AddAttachment(f.ctx, f.ana, e.ID, "big.png", "image/png", make([]byte, 101))
	mustKind(t, err, TooLarge)
	ro := f.tokenActor(f.ana, "ro", ScopeRead)
	_, err = f.s.AddAttachment(f.ctx, ro, e.ID, "p.png", "image/png", pngHeader)
	mustKind(t, err, Forbidden)
	_, err = f.s.AddAttachment(f.ctx, f.eve, e.ID, "p.png", "image/png", pngHeader)
	mustKind(t, err, NotFound)
	for i := 0; i < 20; i++ {
		_, err = f.s.AddAttachment(f.ctx, f.ana, e.ID, "f.txt", "text/plain", []byte("x"))
		mustOK(t, err)
	}
	_, err = f.s.AddAttachment(f.ctx, f.ana, e.ID, "21.png", "image/png", pngHeader)
	fieldErr(t, err, "attachments")
	if st.Len() != 0 {
		t.Fatalf("rejected uploads wrote %d objects", st.Len())
	}
}

func TestObjectStorageOutage(t *testing.T) {
	f := newFixture(t)
	st := withStore(f)
	e := f.add(f.ana, CreateEntryInput{Type: "note", Title: "n"})
	stored, err := f.s.AddAttachment(f.ctx, f.ana, e.ID, "ok.png", "image/png", pngHeader)
	mustOK(t, err)
	pdf, err := f.s.AddAttachment(f.ctx, f.ana, e.ID, "r.pdf", "application/pdf", []byte("%PDF-1.4"))
	mustOK(t, err)

	st.SetDown(true)
	_, err = f.s.AddAttachment(f.ctx, f.ana, e.ID, "new.png", "image/png", pngHeader)
	mustKind(t, err, Unavailable)
	if !strings.Contains(err.Error(), "try again") {
		t.Errorf("message = %v", err)
	}
	list, err := f.s.ListAttachments(f.ctx, f.ana, e.ID)
	mustOK(t, err)
	if len(list) != 2 {
		t.Fatalf("an attachment was created during the outage: %d", len(list))
	}
	got, err := f.s.GetEntry(f.ctx, f.ana, e.ID)
	mustOK(t, err)
	if got.AttachmentCount != 2 {
		t.Fatalf("entry read during outage: %+v", got)
	}
	_, _, err = f.s.GetAttachmentContent(f.ctx, f.ana, stored.ID)
	mustKind(t, err, Unavailable)
	if string(readAll(t, f, f.ana, pdf.ID)) != "%PDF-1.4" {
		t.Error("PostgreSQL attachment unreadable during outage")
	}
	// Non-members are refused before the store is touched.
	before := st.Gets()
	_, _, err = f.s.GetAttachmentContent(f.ctx, f.eve, stored.ID)
	mustKind(t, err, NotFound)
	if st.Gets() != before {
		t.Error("store was read for a non-member")
	}

	// Storage switched off while object rows exist.
	st.SetDown(false)
	f.s.cfg.Objects = nil
	_, _, err = f.s.GetAttachmentContent(f.ctx, f.ana, stored.ID)
	mustKind(t, err, Unavailable)
	f.s.cfg.Objects = st

	// A lost object is reported as missing, not as an outage.
	st.Lose(storageKey(t, f, stored.ID))
	_, _, err = f.s.GetAttachmentContent(f.ctx, f.ana, stored.ID)
	mustKind(t, err, NotFound)
}

func TestObjectStorageCommitFailureQueuesKey(t *testing.T) {
	f := newFixture(t)
	st := withStore(f)
	e := f.add(f.ana, CreateEntryInput{Type: "note", Title: "n"})
	// Make the insert fail after the object was written.
	_, err := f.s.pool.Exec(f.ctx, `ALTER TABLE attachments ADD CONSTRAINT test_no_inserts CHECK (filename <> 'fail.png')`)
	mustOK(t, err)
	_, err = f.s.AddAttachment(f.ctx, f.ana, e.ID, "fail.png", "image/png", pngHeader)
	if err == nil {
		t.Fatal("insert should have failed")
	}
	if st.Len() != 1 || queued(t, f) != 1 {
		t.Fatalf("objects %d, queued %d", st.Len(), queued(t, f))
	}
	n, err := f.s.PurgeDeletedObjects(f.ctx, 10)
	mustOK(t, err)
	if n != 1 || st.Len() != 0 || queued(t, f) != 0 {
		t.Fatalf("purge removed %d; objects %d, queued %d", n, st.Len(), queued(t, f))
	}
}

func TestPurgeDeletedObjects(t *testing.T) {
	f := newFixture(t)
	st := withStore(f)
	e1 := f.add(f.ana, CreateEntryInput{Type: "note", Title: "1"})
	e2 := f.add(f.ana, CreateEntryInput{Type: "note", Title: "2"})
	add := func(entryID string) *Attachment {
		a, err := f.s.AddAttachment(f.ctx, f.ana, entryID, "p.png", "image/png", pngHeader)
		mustOK(t, err)
		return a
	}
	direct := add(e1.ID)
	add(e1.ID)
	add(e2.ID)
	add(e2.ID)
	if st.Len() != 4 {
		t.Fatalf("objects = %d", st.Len())
	}

	st.SetDown(true)
	mustOK(t, f.s.DeleteAttachment(f.ctx, f.ana, direct.ID))
	mustOK(t, f.s.DeleteEntry(f.ctx, f.ana, e1.ID))
	if queued(t, f) != 2 {
		t.Fatalf("queued = %d", queued(t, f))
	}
	n, err := f.s.PurgeDeletedObjects(f.ctx, 10)
	mustOK(t, err)
	var attempts int
	var lastErr string
	mustOK(t, f.s.pool.QueryRow(f.ctx, `SELECT max(attempts), coalesce(max(last_error), '') FROM attachment_object_deletions`).Scan(&attempts, &lastErr))
	if n != 0 || queued(t, f) != 2 || attempts != 1 || !strings.Contains(lastErr, "refused") {
		t.Fatalf("outage purge: n %d queued %d attempts %d err %q", n, queued(t, f), attempts, lastErr)
	}

	st.SetDown(false)
	mustOK(t, f.s.DeleteCollection(f.ctx, f.ana, f.casa.ID, "Casa"))
	// An already-missing object counts as deleted.
	_, err = f.s.pool.Exec(f.ctx, `INSERT INTO attachment_object_deletions (storage_key) VALUES ('attachments/gone')`)
	mustOK(t, err)
	n, err = f.s.PurgeDeletedObjects(f.ctx, 10)
	mustOK(t, err)
	if n != 5 || queued(t, f) != 0 || st.Len() != 0 {
		t.Fatalf("purge: n %d queued %d objects %d", n, queued(t, f), st.Len())
	}
}

func TestRunObjectPurger(t *testing.T) {
	f := newFixture(t)
	st := withStore(f)
	e := f.add(f.ana, CreateEntryInput{Type: "note", Title: "n"})
	_, err := f.s.AddAttachment(f.ctx, f.ana, e.ID, "p.png", "image/png", pngHeader)
	mustOK(t, err)
	ctx, cancel := context.WithCancel(f.ctx)
	done := make(chan struct{})
	go func() { f.s.RunObjectPurger(ctx, time.Hour); close(done) }()
	mustOK(t, f.s.DeleteEntry(f.ctx, f.ana, e.ID)) // the nudge, not the hourly tick, must purge
	deadline := time.Now().Add(5 * time.Second)
	for st.Len() != 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done
	if st.Len() != 0 {
		t.Fatal("purger did not remove the object after a delete")
	}
}
