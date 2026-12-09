package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strconv"
	"strings"
	"testing"

	"github.com/Dash-AI-Tools/memi/internal/core"
	"github.com/Dash-AI-Tools/memi/internal/objectstore/objectstoretest"
	"github.com/Dash-AI-Tools/memi/internal/testdb"
)

type env struct {
	t     *testing.T
	h     http.Handler
	write string
	read  string
}

func newEnv(t *testing.T) *env { return newEnvStore(t, nil) }

// newEnvStore is newEnv with image attachments in an object store.
func newEnvStore(t *testing.T, store core.ObjectStore) *env {
	t.Helper()
	pool, _ := testdb.New(t)
	svc := core.NewService(pool, core.Config{DefaultTimezone: "Europe/Madrid", DefaultCurrency: "EUR",
		MaxUploadBytes: 1 << 20, BaseURL: "http://memi.test", AllowSignup: true, BcryptCost: 4, Objects: store})
	u, err := svc.Register(context.Background(), core.RegisterInput{Name: "Ana", Email: "ana@example.com", Password: "correct horse battery"})
	if err != nil {
		t.Fatal(err)
	}
	actor := core.Actor{UserID: u.ID, Scope: core.ScopeWrite}
	_, w, err := svc.CreateToken(context.Background(), actor, core.CreateTokenInput{Name: "phone", Scope: core.ScopeWrite})
	if err != nil {
		t.Fatal(err)
	}
	_, r, err := svc.CreateToken(context.Background(), actor, core.CreateTokenInput{Name: "reader", Scope: core.ScopeRead})
	if err != nil {
		t.Fatal(err)
	}
	return &env{t: t, h: New(svc), write: w, read: r}
}

func (e *env) do(method, path, token string, body io.Reader, hdr ...string) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequest(method, path, body)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func (e *env) json(method, path, token string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	return e.do(method, path, token, r, "Content-Type", "application/json")
}

func decode(t *testing.T, rec *httptest.ResponseRecorder, want int) map[string]any {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status %d, want %d: %s", rec.Code, want, rec.Body.String())
	}
	var m map[string]any
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
			t.Fatalf("decode %q: %v", rec.Body.String(), err)
		}
	}
	return m
}

func errOf(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) map[string]any {
	t.Helper()
	m := decode(t, rec, status)
	eo, _ := m["error"].(map[string]any)
	if eo["code"] != code || eo["message"] == "" {
		t.Fatalf("error = %v, want code %s", m, code)
	}
	details, ok := eo["details"].(map[string]any)
	if !ok {
		t.Fatalf("details missing: %v", eo)
	}
	return details
}

func TestUnauthorized(t *testing.T) {
	e := newEnv(t)
	for _, path := range []string{"/api/v1/entries", "/api/v1/me", "/api/v1/nope"} {
		rec := e.do("GET", path, "", nil)
		errOf(t, rec, 401, "unauthorized")
		if !strings.HasPrefix(rec.Header().Get("WWW-Authenticate"), "Bearer") {
			t.Errorf("%s: WWW-Authenticate = %q", path, rec.Header().Get("WWW-Authenticate"))
		}
	}
	errOf(t, e.do("GET", "/api/v1/entries", "memi_bogus", nil), 401, "unauthorized")
	errOf(t, e.do("GET", "/api/v1/nope", e.write, nil), 404, "not_found")
}

func TestMeCollectionsTypes(t *testing.T) {
	e := newEnv(t)
	me := decode(t, e.do("GET", "/api/v1/me", e.write, nil), 200)
	if me["name"] != "Ana" || me["scope"] != "write" || me["token_name"] != "phone" {
		t.Errorf("me = %v", me)
	}
	slug := me["default_collection"].(string)
	cols := decode(t, e.do("GET", "/api/v1/collections", e.write, nil), 200)
	if len(cols["collections"].([]any)) != 1 {
		t.Errorf("collections = %v", cols)
	}
	ty := decode(t, e.do("GET", "/api/v1/collections/"+slug+"/types", e.write, nil), 200)
	if len(ty["types"].([]any)) == 0 || ty["currency"] != "EUR" {
		t.Errorf("types = %v", ty)
	}
	errOf(t, e.do("GET", "/api/v1/collections/nope/types", e.write, nil), 404, "not_found")
}

func TestEntryLifecycle(t *testing.T) {
	e := newEnv(t)
	rec := e.json("POST", "/api/v1/entries", e.write, map[string]any{"type": "note", "title": "Wifi password changed"})
	created := decode(t, rec, 201)
	id := created["id"].(string)
	if created["created_via"] != "phone" || created["type"] != "note" || rec.Header().Get("Location") == "" {
		t.Errorf("created = %v", created)
	}

	// validation: expense without amount
	d := errOf(t, e.json("POST", "/api/v1/entries", e.write, map[string]any{"type": "expense", "title": "x"}), 422, "validation")
	if d["amount"] == nil {
		t.Errorf("details should name amount: %v", d)
	}
	// unknown type -> valid keys in message
	d = errOf(t, e.json("POST", "/api/v1/entries", e.write, map[string]any{"type": "nope", "title": "x"}), 422, "validation")
	if s, _ := d["type"].(string); !strings.Contains(s, "expense") {
		t.Errorf("unknown type should list valid keys: %v", d)
	}
	// malformed/unknown-field JSON
	errOf(t, e.do("POST", "/api/v1/entries", e.write, strings.NewReader(`{"type":"note","titel":"x"}`)), 422, "validation")
	errOf(t, e.do("POST", "/api/v1/entries", e.write, strings.NewReader(``)), 422, "validation")
	// body too large
	big := `{"type":"note","title":"x","body":"` + strings.Repeat("a", 2<<20) + `"}`
	errOf(t, e.do("POST", "/api/v1/entries", e.write, strings.NewReader(big)), 413, "too_large")

	// expenses for listing
	for _, x := range []struct {
		title string
		amt   float64
		cat   string
		tags  []string
	}{{"Pharmacy", 23.1, "health", []string{"health"}}, {"Supermarket", 40, "groceries", []string{"food", "weekly"}}, {"Dentist", 80, "health", []string{"health", "food"}}} {
		decode(t, e.json("POST", "/api/v1/entries", e.write, map[string]any{"type": "expense", "title": x.title,
			"data": map[string]any{"amount": x.amt, "category": x.cat}, "tags": x.tags}), 201)
	}
	list := decode(t, e.do("GET", "/api/v1/entries?type=expense&tag=health&range=this_month&sort=date_asc&limit=1&offset=0", e.write, nil), 200)
	if list["total"].(float64) != 2 || len(list["entries"].([]any)) != 1 {
		t.Errorf("list = %v", list)
	}
	list = decode(t, e.do("GET", "/api/v1/entries?q=pharmacy&author=me", e.write, nil), 200)
	if list["total"].(float64) != 1 {
		t.Errorf("q list = %v", list)
	}
	list = decode(t, e.do("GET", "/api/v1/entries?tag=health&tag=food", e.write, nil), 200)
	if list["total"].(float64) != 1 {
		t.Errorf("multi tag list = %v", list)
	}
	errOf(t, e.do("GET", "/api/v1/entries?limit=abc", e.write, nil), 422, "validation")
	errOf(t, e.do("GET", "/api/v1/entries?range=sometime", e.write, nil), 422, "validation")
	errOf(t, e.do("GET", "/api/v1/entries?collection=nope", e.write, nil), 404, "not_found")

	// PATCH partial
	upd := decode(t, e.json("PATCH", "/api/v1/entries/"+id, e.write, map[string]any{"body": "new password in the fridge"}), 200)
	if upd["body"] != "new password in the fridge" || upd["title"] != "Wifi password changed" {
		t.Errorf("patch = %v", upd)
	}
	got := decode(t, e.do("GET", "/api/v1/entries/"+id, e.read, nil), 200)
	if got["body"] != "new password in the fridge" || got["attachments"] == nil {
		t.Errorf("get = %v", got)
	}

	// read-only token cannot write
	errOf(t, e.json("PATCH", "/api/v1/entries/"+id, e.read, map[string]any{"title": "x"}), 403, "forbidden")
	errOf(t, e.json("POST", "/api/v1/entries", e.read, map[string]any{"type": "note", "title": "x"}), 403, "forbidden")

	// DELETE
	if rec := e.do("DELETE", "/api/v1/entries/"+id, e.write, nil); rec.Code != 204 {
		t.Fatalf("delete status %d", rec.Code)
	}
	errOf(t, e.do("GET", "/api/v1/entries/"+id, e.write, nil), 404, "not_found")
	errOf(t, e.do("GET", "/api/v1/entries/not-a-uuid", e.write, nil), 404, "not_found")
}

func upload(t *testing.T, e *env, token, entryID, field, filename, ctype string, content []byte) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{"name": field, "filename": filename}))
	h.Set("Content-Type", ctype)
	pw, _ := mw.CreatePart(h)
	_, _ = pw.Write(content)
	_ = mw.Close()
	return e.do("POST", "/api/v1/entries/"+entryID+"/attachments", token, &buf, "Content-Type", mw.FormDataContentType())
}

func TestAttachments(t *testing.T) {
	e := newEnv(t)
	ent := decode(t, e.json("POST", "/api/v1/entries", e.write, map[string]any{"type": "note", "title": "Receipt"}), 201)
	id := ent["id"].(string)

	pdf := []byte("%PDF-1.4 receipt")
	att := decode(t, upload(t, e, e.write, id, "file", "receipt.pdf", "application/pdf", pdf), 201)
	if att["filename"] != "receipt.pdf" || att["size_bytes"].(float64) != float64(len(pdf)) {
		t.Fatalf("attachment = %v", att)
	}
	rec := e.do("GET", "/api/v1/attachments/"+att["id"].(string), e.write, nil)
	if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), pdf) {
		t.Fatalf("download %d %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/pdf" {
		t.Errorf("content-type %q", got)
	}
	if !strings.HasPrefix(rec.Header().Get("Content-Disposition"), "inline") || !strings.Contains(rec.Header().Get("Content-Disposition"), "receipt.pdf") {
		t.Errorf("disposition %q", rec.Header().Get("Content-Disposition"))
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("nosniff missing")
	}

	// HTML must be downloaded, never rendered; hostile filename is escaped
	html := decode(t, upload(t, e, e.write, id, "file", "x\"; evil=1.html", "text/html", []byte("<script>alert(1)</script>")), 201)
	rec = e.do("GET", "/api/v1/attachments/"+html["id"].(string), e.write, nil)
	cd := rec.Header().Get("Content-Disposition")
	if !strings.HasPrefix(cd, "attachment") || strings.Count(strings.ReplaceAll(cd, `\"`, ""), `"`) != 2 {
		t.Errorf("disposition %q", cd)
	}
	svg := decode(t, upload(t, e, e.write, id, "file", "pic.svg", "image/svg+xml", []byte("<svg/>")), 201)
	if cd := e.do("GET", "/api/v1/attachments/"+svg["id"].(string), e.write, nil).Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment") {
		t.Errorf("svg should not be inline: %q", cd)
	}
	png := decode(t, upload(t, e, e.write, id, "file", "pic.png", "image/png", []byte("\x89PNG\r\n\x1a\nxxxx")), 201)
	if cd := e.do("GET", "/api/v1/attachments/"+png["id"].(string), e.write, nil).Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "inline") {
		t.Errorf("png should be inline: %q", cd)
	}

	// too large (limit 1 MiB)
	errOf(t, upload(t, e, e.write, id, "file", "big.bin", "application/octet-stream", make([]byte, 2<<20)), 413, "too_large")
	errOf(t, upload(t, e, e.write, id, "file", "mid.bin", "application/octet-stream", make([]byte, 1<<20+10)), 413, "too_large")
	// wrong field / read-only / unknown entry
	errOf(t, upload(t, e, e.write, id, "doc", "a.txt", "text/plain", []byte("x")), 422, "validation")
	errOf(t, upload(t, e, e.read, id, "file", "a.txt", "text/plain", []byte("x")), 403, "forbidden")
	errOf(t, upload(t, e, e.write, "00000000-0000-0000-0000-000000000000", "file", "a.txt", "text/plain", []byte("x")), 404, "not_found")
	errOf(t, e.do("POST", "/api/v1/entries/"+id+"/attachments", e.write, strings.NewReader("x"), "Content-Type", "text/plain"), 422, "validation")

	got := decode(t, e.do("GET", "/api/v1/entries/"+id, e.read, nil), 200)
	if len(got["attachments"].([]any)) != 4 {
		t.Errorf("attachments = %v", got["attachments"])
	}
	errOf(t, e.do("GET", "/api/v1/attachments/not-a-uuid", e.write, nil), 404, "not_found")
}

func TestAttachmentsInObjectStorage(t *testing.T) {
	st := objectstoretest.New()
	e := newEnvStore(t, st)
	ent := decode(t, e.json("POST", "/api/v1/entries", e.write, map[string]any{"type": "note", "title": "Photo"}), 201)
	id := ent["id"].(string)
	img := []byte("\x89PNG\r\n\x1a\nimage bytes")
	att := decode(t, upload(t, e, e.write, id, "file", "pic.png", "image/png", img), 201)
	if st.Len() != 1 {
		t.Fatalf("objects = %d", st.Len())
	}
	for k := range att {
		if strings.Contains(k, "storage") || strings.Contains(k, "key") {
			t.Errorf("attachment exposes %s: %v", k, att)
		}
	}
	rec := e.do("GET", "/api/v1/attachments/"+att["id"].(string), e.read, nil)
	if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), img) || rec.Header().Get("Content-Length") != strconv.Itoa(len(img)) ||
		!strings.HasPrefix(rec.Header().Get("Content-Disposition"), "inline") || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("download %d %v", rec.Code, rec.Header())
	}
	html := decode(t, upload(t, e, e.write, id, "file", "x.html", "text/html", []byte("<script>alert(1)</script>")), 201)
	if cd := e.do("GET", "/api/v1/attachments/"+html["id"].(string), e.write, nil).Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment") {
		t.Errorf("html disposition %q", cd)
	}

	st.SetDown(true)
	errOf(t, e.do("GET", "/api/v1/attachments/"+att["id"].(string), e.write, nil), 503, "unavailable")
	errOf(t, upload(t, e, e.write, id, "file", "new.png", "image/png", img), 503, "unavailable")
	got := decode(t, e.do("GET", "/api/v1/entries/"+id, e.read, nil), 200)
	if len(got["attachments"].([]any)) != 2 {
		t.Errorf("attachments during outage = %v", got["attachments"])
	}
}

func TestAggregate(t *testing.T) {
	e := newEnv(t)
	for _, x := range []struct {
		amt float64
		cat string
	}{{10, "health"}, {5.5, "health"}, {20, "groceries"}} {
		decode(t, e.json("POST", "/api/v1/entries", e.write, map[string]any{"type": "expense", "title": "e",
			"data": map[string]any{"amount": x.amt, "category": x.cat}}), 201)
	}
	res := decode(t, e.json("POST", "/api/v1/aggregate", e.read, map[string]any{"op": "sum", "field": "amount",
		"types": []string{"expense"}, "range": "this_month", "group_by": "category"}), 200)
	if res["total"].(float64) != 35.5 || res["currency"] != "EUR" || len(res["groups"].([]any)) != 2 {
		t.Errorf("aggregate = %v", res)
	}
	errOf(t, e.json("POST", "/api/v1/aggregate", e.read, map[string]any{"op": "sum"}), 422, "validation")
	errOf(t, e.json("POST", "/api/v1/aggregate", e.read, map[string]any{"op": "median"}), 422, "validation")
}

func TestAnnotationsAndAssignees(t *testing.T) {
	e := newEnv(t)
	made := decode(t, e.json("POST", "/api/v1/entries", e.write, map[string]any{
		"type": "task", "title": "Renew passport", "assignees": []string{"me", "agent:phone"}}), 201)
	id := made["id"].(string)
	as, _ := made["assignees"].([]any)
	if len(as) != 2 || as[1].(map[string]any)["kind"] != "agent" || as[1].(map[string]any)["owner"] != "Ana" {
		t.Fatalf("assignees = %v", made["assignees"])
	}

	n1 := decode(t, e.json("POST", "/api/v1/entries/"+id+"/annotations", e.write, map[string]any{"text": "Photos taken"}), 201)
	decode(t, e.json("POST", "/api/v1/entries/"+id+"/annotations", e.write, map[string]any{"text": "Form sent"}), 201)
	if n1["created_via"] != "phone" || n1["author_name"] != "Ana" || n1["text"] != "Photos taken" {
		t.Fatalf("note = %v", n1)
	}
	errOf(t, e.json("POST", "/api/v1/entries/"+id+"/annotations", e.write, map[string]any{"text": " "}), 422, "validation")
	errOf(t, e.json("POST", "/api/v1/entries/"+id+"/annotations", e.read, map[string]any{"text": "x"}), 403, "forbidden")
	errOf(t, e.json("POST", "/api/v1/entries/"+id+"/annotations", e.write, map[string]any{"note": "x"}), 422, "validation")

	got := decode(t, e.json("GET", "/api/v1/entries/"+id, e.read, nil), 200)
	notes, _ := got["annotations"].([]any)
	if len(notes) != 2 || got["annotation_count"].(float64) != 2 || notes[0].(map[string]any)["text"] != "Photos taken" {
		t.Fatalf("entry = %v", got)
	}

	list := decode(t, e.json("GET", "/api/v1/entries?assignee=agent:me", e.write, nil), 200)
	if list["total"].(float64) != 1 {
		t.Fatalf("assignee filter = %v", list)
	}
	list = decode(t, e.json("GET", "/api/v1/entries?assignee=nobody", e.write, nil), 200)
	if list["total"].(float64) != 0 {
		t.Fatalf("nobody = %v", list)
	}
	errOf(t, e.json("GET", "/api/v1/entries?assignee=Zed", e.write, nil), 422, "validation")

	upd := decode(t, e.json("PATCH", "/api/v1/entries/"+id, e.write, map[string]any{"assignees": []string{}}), 200)
	if as, _ := upd["assignees"].([]any); len(as) != 0 {
		t.Fatalf("cleared = %v", upd["assignees"])
	}

	nid := n1["id"].(string)
	errOf(t, e.json("DELETE", "/api/v1/annotations/"+nid, e.read, nil), 403, "forbidden")
	decode(t, e.json("DELETE", "/api/v1/annotations/"+nid, e.write, nil), 204)
	errOf(t, e.json("DELETE", "/api/v1/annotations/"+nid, e.write, nil), 404, "not_found")
}
