package core

import (
	"bytes"
	"context"
	"strings"
	"testing"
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
	meta, data, err := f.s.GetAttachmentContent(f.ctx, f.ana, a.ID)
	mustOK(t, err)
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
