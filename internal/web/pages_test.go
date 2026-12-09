package web

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Dash-AI-Tools/memi/internal/core"
	"github.com/Dash-AI-Tools/memi/internal/objectstore/objectstoretest"
)

// pngBytes is a valid 1x1 PNG.
var pngBytes, _ = base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==")

func (b *browser) upload(path, filename, ctype string, data []byte) resp {
	b.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="file"; filename="`+filename+`"`)
	h.Set("Content-Type", ctype)
	part, _ := mw.CreatePart(h)
	_, _ = part.Write(data)
	_ = mw.Close()
	req, _ := http.NewRequest("POST", b.e.srv.URL+path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	res, err := b.c.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return resp{res, string(body)}
}

// slug returns the slug of the signed-in user's personal collection.
func (b *browser) slug() string {
	b.t.Helper()
	r := b.get("/app")
	return strings.TrimPrefix(r.Header.Get("Location"), "/app/c/")
}

// shared creates a collection owned by b, with the given guests joined as role.
func (e *env) shared(owner *browser, name string, role string, guests ...*browser) string {
	e.t.Helper()
	slug := strings.ToLower(name)
	r := owner.post("/app/collections/new", url.Values{"name": {name}, "timezone": {"Europe/Madrid"}, "currency": {"eur"}})
	wantStatus(e.t, r, 303)
	for _, g := range guests {
		inv := owner.post("/app/c/"+slug+"/invites", url.Values{"role": {role}})
		link := regexp.MustCompile(`/invite/[A-Za-z0-9_-]+`).FindString(inv.Body)
		if link == "" {
			e.t.Fatalf("no invite link: %.500s", inv.Body)
		}
		wantStatus(e.t, g.post(link+"/accept", url.Values{}), 303)
	}
	return slug
}

func (e *env) coreActor(email string) core.Actor { a, _ := e.actor(email); return a }

func (e *env) collID(a core.Actor, slug string) string {
	e.t.Helper()
	c, err := e.open.GetCollection(context.Background(), a, slug)
	if err != nil {
		e.t.Fatal(err)
	}
	return c.ID
}

func TestEntryCreateValidationThenFeed(t *testing.T) {
	e := newEnv(t, true)
	b := e.browser()
	b.signup("Ana", "ana@example.com")
	slug := b.slug()
	base := "/app/c/" + slug

	form := b.get(base + "/entries/new?type=expense")
	wantStatus(t, form, 200)
	wantBody(t, form, `name="f_amount"`, `step="any"`, `type="number"`, `name="f_category"`, `name="f_spent_on"`, `type="date"`, "Amount in USD")

	picker := b.get(base + "/entries/new")
	wantStatus(t, picker, 200)
	wantBody(t, picker, "Expense", "type=expense")

	// Missing amount: re-rendered with values preserved and the error shown.
	bad := b.post(base+"/entries/new?type=expense", url.Values{
		"type": {"expense"}, "title": {"Lunch with <b>Sam</b>"}, "f_category": {"dining"}, "f_spent_on": {"2026-03-05"},
		"tags": {"food, Work"}, "body": {"two\nlines"},
	})
	wantStatus(t, bad, 422)
	wantBody(t, bad, `value="Lunch with <b>Sam</b>"`, "Amount is required", `aria-invalid="true"`, `value="2026-03-05"`, "food, Work")
	if !regexp.MustCompile(`<option value="dining" selected>`).MatchString(bad.Body) {
		t.Errorf("select value not preserved:\n%.3000s", bad.Body)
	}
	wantNoBody(t, bad, "Lunch with <b>Sam</b></a>")

	ok := b.post(base+"/entries/new?type=expense", url.Values{
		"type": {"expense"}, "title": {"Lunch"}, "f_amount": {"12.5"}, "f_category": {"dining"}, "f_spent_on": {"2026-03-05"}, "tags": {"food"},
	})
	wantStatus(t, ok, 303)
	detail := b.follow(ok)
	wantStatus(t, detail, 200)
	wantBody(t, detail, "Entry saved", "Lunch", "$12.50", "5 Mar 2026", "dining", "Ana via web", "#food")

	feed := b.get(base)
	wantBody(t, feed, "Lunch", "by Ana via web", "Expense", "$12.50", "5 Mar 2026", "#food", "(1-1 of 1)")

	// Filters narrow the feed.
	wantBody(t, b.get(base+"?type=note"), "No entries match")
	wantBody(t, b.get(base+"?q=lunch&type=expense"), "Lunch")
	wantBody(t, b.get(base+"?tag=food"), "Lunch")
	wantBody(t, b.get(base+"?range=yesterday&from=2026-01-01"), "use either range")

	// Edit: change the amount, clear the category.
	id := regexp.MustCompile(`/entries/([0-9a-f-]{36})`).FindStringSubmatch(ok.Header.Get("Location"))[1]
	edit := b.get(base + "/entries/" + id + "/edit")
	wantStatus(t, edit, 200)
	wantBody(t, edit, `value="12.5"`, `value="Lunch"`)
	up := b.post(base+"/entries/"+id+"/edit", url.Values{"title": {"Lunch"}, "f_amount": {"20"}, "f_category": {""}, "f_spent_on": {"2026-03-05"}})
	wantStatus(t, up, 303)
	d2 := b.follow(up)
	wantBody(t, d2, "$20.00", "Entry updated")
	wantNoBody(t, d2, "dining")

	del := b.post(base+"/entries/"+id+"/delete", url.Values{})
	wantStatus(t, del, 303)
	wantBody(t, b.follow(del), "Entry deleted", "Nothing remembered yet")
}

func TestEntryDetailFormattingAndViewer(t *testing.T) {
	e := newEnv(t, true)
	ana, luis := e.browser(), e.browser()
	ana.signup("Ana", "ana@example.com")
	luis.signup("Luis", "luis@example.com")
	slug := e.shared(ana, "Casa", "viewer", luis)
	actor := e.coreActor("ana@example.com")
	cid := e.collID(actor, slug)
	ctx := context.Background()

	ev, err := e.open.CreateEntry(ctx, actor, cid, core.CreateEntryInput{Type: "event", Title: "Dinner", Body: "Bring <script>alert(1)</script>\nwine",
		Data: map[string]any{"starts_at": "2026-12-05T18:30", "location": "Casa"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.open.CreateEntry(ctx, actor, cid, core.CreateEntryInput{Type: "expense", Title: "Groceries",
		Data: map[string]any{"amount": 1234.5, "paid_by": "me", "spent_on": "2026-03-05"}}); err != nil {
		t.Fatal(err)
	}
	tk, err := e.open.CreateEntry(ctx, actor, cid, core.CreateEntryInput{Type: "task", Title: "Plan", Data: map[string]any{"done": true}, Assignees: []string{"me"}})
	if err != nil {
		t.Fatal(err)
	}
	base := "/app/c/" + slug

	d := ana.get(base + "/entries/" + ev.ID)
	wantStatus(t, d, 200)
	wantBody(t, d, "5 Dec 2026, 18:30", "Casa", "Edit", "Delete", "Upload")
	if !strings.Contains(d.Body, "Bring &lt;script&gt;alert(1)&lt;/script&gt;") || strings.Contains(d.Body, "<script>alert") {
		t.Errorf("description not escaped")
	}
	wantBody(t, ana.get(base+"/entries/"+tk.ID), "Yes", "Ana")
	wantBody(t, ana.get(base), "€1,234.50", "5 Mar 2026")

	v := luis.get(base + "/entries/" + ev.ID)
	wantStatus(t, v, 200)
	wantBody(t, v, "Dinner", "5 Dec 2026, 18:30")
	wantNoBody(t, v, "/edit", `value="Delete"`, ">Delete<", "Upload", "New entry")
	wantNoBody(t, luis.get(base), "New entry")
	wantStatus(t, luis.get(base+"/entries/new?type=note"), 403)
	wantStatus(t, luis.post(base+"/entries/"+ev.ID+"/edit", url.Values{"title": {"x"}}), 403)
	wantStatus(t, luis.post(base+"/entries/"+ev.ID+"/delete", url.Values{}), 403)

	stranger := e.browser()
	stranger.signup("Eve", "eve@example.com")
	wantStatus(t, stranger.get(base+"/entries/"+ev.ID), 404)
	// An entry id from another collection is not reachable via this one.
	wantStatus(t, ana.get("/app/c/"+ana.slug()+"/entries/"+ev.ID), 404)
}

func TestAttachmentsUploadDownload(t *testing.T) {
	e := newEnvMax(t, true, 2048)
	ana, luis, eve := e.browser(), e.browser(), e.browser()
	ana.signup("Ana", "ana@example.com")
	luis.signup("Luis", "luis@example.com")
	eve.signup("Eve", "eve@example.com")
	slug := e.shared(ana, "Casa", "viewer", luis)
	actor := e.coreActor("ana@example.com")
	cid := e.collID(actor, slug)
	en, err := e.open.CreateEntry(context.Background(), actor, cid, core.CreateEntryInput{Type: "note", Title: "Photos"})
	if err != nil {
		t.Fatal(err)
	}
	base := "/app/c/" + slug + "/entries/" + en.ID

	up := ana.upload(base+"/attachments", "pic.png", "image/png", pngBytes)
	wantStatus(t, up, 303)
	up = ana.upload(base+"/attachments", "evil<1>.html", "text/html", []byte("<script>alert(1)</script>"))
	wantStatus(t, up, 303)
	d := ana.follow(up)
	wantBody(t, d, "File attached", "pic.png", "evil_1_.html", "Remove")

	atts, _ := e.open.ListAttachments(context.Background(), actor, en.ID)
	if len(atts) != 2 {
		t.Fatalf("attachments = %d", len(atts))
	}
	var png, html core.Attachment
	for _, a := range atts {
		if a.ContentType == "image/png" {
			png = a
		} else {
			html = a
		}
	}
	r := ana.get("/files/" + png.ID)
	wantStatus(t, r, 200)
	if r.Header.Get("X-Content-Type-Options") != "nosniff" || r.Header.Get("Content-Type") != "image/png" ||
		!strings.HasPrefix(r.Header.Get("Content-Disposition"), "inline") || r.Body != string(pngBytes) {
		t.Errorf("png headers: %v", r.Header)
	}
	r = ana.get("/files/" + html.ID)
	wantStatus(t, r, 200)
	if !strings.HasPrefix(r.Header.Get("Content-Disposition"), "attachment") || r.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("html headers: %v", r.Header)
	}
	// Viewers can download but not delete.
	wantStatus(t, luis.get("/files/"+png.ID), 200)
	wantStatus(t, luis.post("/app/attachments/"+png.ID+"/delete", url.Values{}), 403)
	// Non-members and signed-out visitors cannot.
	wantStatus(t, eve.get("/files/"+png.ID), 404)
	anon := e.browser().get("/files/" + png.ID)
	wantStatus(t, anon, 303)
	if !strings.HasPrefix(anon.Header.Get("Location"), "/login") {
		t.Errorf("anon redirect = %q", anon.Header.Get("Location"))
	}

	// Bearer token download, no session cookie.
	_, secret, err := e.open.CreateToken(context.Background(), actor, core.CreateTokenInput{Name: "agent", Scope: core.ScopeRead})
	if err != nil {
		t.Fatal(err)
	}
	tb := e.browser()
	br := tb.do("GET", "/files/"+png.ID, nil, "Authorization", "Bearer "+secret)
	wantStatus(t, br, 200)
	if br.Body != string(pngBytes) {
		t.Error("bearer body mismatch")
	}
	wantStatus(t, tb.do("GET", "/files/"+png.ID, nil, "Authorization", "Bearer memi_bogus"), 401)
	_, es, _ := e.open.CreateToken(context.Background(), e.coreActor("eve@example.com"), core.CreateTokenInput{Name: "eve", Scope: core.ScopeRead})
	wantStatus(t, tb.do("GET", "/files/"+png.ID, nil, "Authorization", "Bearer "+es), 404)

	// Too large: friendly message instead of a failure.
	big := ana.upload(base+"/attachments", "big.bin", "application/octet-stream", bytes.Repeat([]byte("x"), 4096))
	wantStatus(t, big, 303)
	wantBody(t, ana.follow(big), "too large")
	huge := ana.upload(base+"/attachments", "huge.bin", "application/octet-stream", bytes.Repeat([]byte("x"), 3<<20))
	wantStatus(t, huge, 303)
	wantBody(t, ana.follow(huge), "too large")

	// Delete.
	del := ana.post("/app/attachments/"+html.ID+"/delete", url.Values{"next": {base}})
	wantStatus(t, del, 303)
	wantBody(t, ana.follow(del), "Attachment removed")
	wantStatus(t, ana.get("/files/"+html.ID), 404)
}

func TestTypePagesAddFieldShowsInEntryForm(t *testing.T) {
	e := newEnv(t, true)
	b := e.browser()
	b.signup("Ana", "ana@example.com")
	base := "/app/c/" + b.slug()

	list := b.get(base + "/types")
	wantStatus(t, list, 200)
	wantBody(t, list, "Expense", "<code", "4 fields", "Edit", "New type")
	wantNoBody(t, b.get(base+"/entries/new?type=expense"), `name="f_store"`)

	edit := b.get(base + "/types/expense/edit")
	wantStatus(t, edit, 200)
	wantBody(t, edit, `name="fields_0_key"`, `value="amount"`, `name="fields_3_key"`, `name="fields_4_key"`, "data-rows-add")
	form := url.Values{"name": {"Expense"}, "description": {"Money spent"}, "icon": {"💸"}, "color": {"#dc2626"}, "date_field": {"spent_on"}}
	existing := []struct{ key, label, kind, opts string }{
		{"amount", "Amount", "money", ""}, {"category", "Category", "select", "groceries, dining, other"},
		{"paid_by", "Paid by", "person", ""}, {"spent_on", "Spent on", "date", ""},
	}
	for i, f := range existing {
		p := "fields_" + string(rune('0'+i)) + "_"
		form.Set(p+"key", f.key)
		form.Set(p+"label", f.label)
		form.Set(p+"kind", f.kind)
		form.Set(p+"options", f.opts)
		form.Set(p+"existing", "1")
	}
	form.Set("fields_0_required", "1")
	form.Set("fields_4_key", "store")
	form.Set("fields_4_label", "Store")
	form.Set("fields_4_kind", "text")
	// invalid first: bad select with no options
	bad := url.Values{}
	for k, v := range form {
		bad[k] = v
	}
	bad.Set("fields_5_key", "tagged")
	bad.Set("fields_5_kind", "select")
	r := b.post(base+"/types/expense/edit", bad)
	wantStatus(t, r, 422)
	wantBody(t, r, "at least one option", `value="tagged"`, `value="store"`)

	ok := b.post(base+"/types/expense/edit", form)
	wantStatus(t, ok, 303)
	wantBody(t, b.follow(ok), "Type saved", "5 fields")
	nf := b.get(base + "/entries/new?type=expense")
	wantBody(t, nf, `name="f_store"`, "Store")

	// Create a type; key problems show on the key input; then success and delete.
	dup := b.post(base+"/types/new", url.Values{"name": {"Pet"}, "key": {"Bad Key"}, "fields_0_key": {"vet"}, "fields_0_kind": {"text"}})
	wantStatus(t, dup, 422)
	wantBody(t, dup, "not a valid key", `value="Pet"`, `value="vet"`)
	mk := b.post(base+"/types/new", url.Values{"name": {"Pet"}, "key": {"pet"}, "icon": {"🐾"},
		"fields_0_key": {"vet"}, "fields_0_kind": {"text"}, "fields_1_key": {""}, "fields_1_kind": {"text"}})
	wantStatus(t, mk, 303)
	wantBody(t, b.follow(mk), "Type created", "Pet", "1 field ")
	wantStatus(t, b.post(base+"/types/pet/delete", url.Values{}), 303)
	// In use: deletion is refused with the entry count.
	if _, err := e.open.CreateEntry(context.Background(), e.coreActor("ana@example.com"), e.collID(e.coreActor("ana@example.com"), b.slug()),
		core.CreateEntryInput{Type: "note", Title: "x"}); err != nil {
		t.Fatal(err)
	}
	wantBody(t, b.get(base+"/types"), "used by 1 entry")
	wantBody(t, b.get(base+"/types/note/edit"), "1 entry uses this type")
	wantBody(t, b.follow(b.post(base+"/types/note/delete", url.Values{})), "used by 1")
}

func TestDashboardsOverviewAndAuthorFilter(t *testing.T) {
	e := newEnv(t, true)
	ana, luis := e.browser(), e.browser()
	ana.signup("Ana", "ana@example.com")
	luis.signup("Luis", "luis@example.com")

	// Overview renders on a brand new collection.
	pslug := ana.slug()
	list := ana.get("/app/c/" + pslug + "/dashboards")
	wantStatus(t, list, 200)
	id := regexp.MustCompile(`/dashboards/([0-9a-f-]{36})`).FindStringSubmatch(list.Body)[1]
	ov := ana.get("/app/c/" + pslug + "/dashboards/" + id)
	wantStatus(t, ov, 200)
	wantBody(t, ov, "Overview", "Coming up", "Spent this month", "Spending by category", "Open debts", "Goals", "Recent notes", "Nothing here yet")
	wantNoBody(t, ov, `role="alert">`)
	wantBody(t, ana.get("/app/c/"+pslug), `>Overview<`)

	slug := e.shared(ana, "Casa", "editor", luis)
	aa, la := e.coreActor("ana@example.com"), e.coreActor("luis@example.com")
	cid := e.collID(aa, slug)
	today := time.Now().Format("2006-01-02")
	ctx := context.Background()
	for _, x := range []struct {
		a      core.Actor
		amount float64
		cat    string
	}{{aa, 10, "dining"}, {aa, 30, "groceries"}, {la, 5, "dining"}} {
		if _, err := e.open.CreateEntry(ctx, x.a, cid, core.CreateEntryInput{Type: "expense", Title: "x",
			Data: map[string]any{"amount": x.amount, "category": x.cat, "spent_on": today}}); err != nil {
			t.Fatal(err)
		}
	}
	ds, _ := e.open.ListDashboards(ctx, aa, cid)
	base := "/app/c/" + slug + "/dashboards/" + ds[0].ID
	all := ana.get(base)
	wantStatus(t, all, 200)
	wantBody(t, all, "€45.00", "groceries", "dining", "€30.00", `style="width: 100%"`)

	mem, _ := e.open.ListMembers(ctx, aa, cid)
	var luisID string
	for _, m := range mem {
		if m.Name == "Luis" {
			luisID = m.UserID
		}
	}
	only := ana.get(base + "?author=" + luisID)
	wantStatus(t, only, 200)
	wantBody(t, only, "€5.00", "dining", "Luis")
	wantNoBody(t, only, "€45.00", "groceries")
	wantBody(t, ana.get(base+"?author=nobody-here"), "no member")
	wantBody(t, ana.get(base+"?range=last_week"), "Spent this month")

	// Create a dashboard from the form with a metric view.
	form := url.Values{"name": {"Totals"}, "description": {"sums"},
		"v.0.title": {"All spending"}, "v.0.kind": {"metric"}, "v.0.width": {"half"}, "v.0.types": {"expense"},
		"v.0.op": {"sum"}, "v.0.field": {"amount"}, "v.0.w.0.field": {"category"}, "v.0.w.0.op": {"eq"}, "v.0.w.0.value": {"dining"},
		"v.1.title": {""}, "v.1.kind": {"list"}, "v.1.width": {"full"}}
	cr := ana.post("/app/c/"+slug+"/dashboards/new", form)
	wantStatus(t, cr, 303)
	dv := ana.follow(cr)
	wantStatus(t, dv, 200)
	wantBody(t, dv, "Totals", "All spending", "€15.00", "Total of 2 expenses", "Dashboard saved")
	nid := regexp.MustCompile(`/dashboards/([0-9a-f-]{36})`).FindStringSubmatch(cr.Header.Get("Location"))[1]

	// Edit form is prefilled.
	ef := ana.get("/app/c/" + slug + "/dashboards/" + nid + "/edit")
	wantStatus(t, ef, 200)
	wantBody(t, ef, `value="All spending"`, `value="dining"`, `value="amount"`, "views_json")

	// Invalid metric field: the error shows with the view and values are kept.
	form.Set("v.0.field", "nope")
	bad := ana.post("/app/c/"+slug+"/dashboards/"+nid+"/edit", form)
	wantStatus(t, bad, 422)
	wantBody(t, bad, "unknown field", `value="All spending"`, `value="nope"`, "view-err")

	// A changed JSON box wins.
	js := `[{"title":"By JSON","kind":"metric","filter":{"types":["expense"]}}]`
	jf := url.Values{"name": {"Totals"}, "views_json": {js}, "views_json_sum": {"stale"}, "v.0.title": {"ignored"}, "v.0.kind": {"list"}}
	jr := ana.post("/app/c/"+slug+"/dashboards/"+nid+"/edit", jf)
	wantStatus(t, jr, 303)
	wantBody(t, ana.follow(jr), "By JSON")
	jbad := ana.post("/app/c/"+slug+"/dashboards/"+nid+"/edit", url.Values{"name": {"Totals"}, "views_json": {"{nope"}, "views_json_sum": {"stale"}})
	wantStatus(t, jbad, 422)
	wantBody(t, jbad, "not valid JSON")

	// Viewers do not get editing controls; delete works for editors.
	wantStatus(t, luis.get("/app/c/"+slug+"/dashboards/"+nid), 200)
	wantStatus(t, ana.post("/app/c/"+slug+"/dashboards/"+nid+"/delete", url.Values{}), 303)
	wantStatus(t, ana.get("/app/c/"+slug+"/dashboards/"+nid), 404)
	// Missing name.
	wantStatus(t, ana.post("/app/c/"+slug+"/dashboards/new", url.Values{"name": {""}}), 422)
}

func TestEntryNotesAndAssignees(t *testing.T) {
	e := newEnv(t, true)
	ana, luis := e.browser(), e.browser()
	ana.signup("Ana", "ana@example.com")
	luis.signup("Luis", "luis@example.com")
	slug := e.shared(ana, "Casa", "editor", luis)
	base := "/app/c/" + slug
	ctx := context.Background()
	anaA, luisA := e.coreActor("ana@example.com"), e.coreActor("luis@example.com")
	tok, _, err := e.open.CreateToken(ctx, luisA, core.CreateTokenInput{Name: "Claude on laptop", Scope: core.ScopeWrite})
	if err != nil {
		t.Fatal(err)
	}
	_, luisU := e.actor("luis@example.com")

	// The form lists members and agents; an entry can go to both.
	form := ana.get(base + "/entries/new?type=task")
	wantBody(t, form, "Assigned to", `value="`+luisU.ID+`"`, `value="agent:`+tok.ID+`"`, "Luis's agent")
	made := ana.post(base+"/entries/new?type=task", url.Values{"type": {"task"}, "title": {"Fix the sink"},
		"assignees": {luisU.ID, "agent:" + tok.ID}})
	wantStatus(t, made, 303)
	id := regexp.MustCompile(`/entries/([0-9a-f-]{36})`).FindStringSubmatch(made.Header.Get("Location"))[1]
	detail := ana.follow(made)
	wantBody(t, detail, "Assigned to", "Luis", "Claude on laptop", "No notes yet", "Add note")

	// An agent annotates twice; people add a note on the page.
	agent, err := e.open.AuthenticateToken(ctx, mustSecret(t, e, luisA))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.open.AddAnnotation(ctx, agent, id, "Bought the washer"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.open.AddAnnotation(ctx, agent, id, "Fixed, no more leak"); err != nil {
		t.Fatal(err)
	}
	empty := ana.post(base+"/entries/"+id+"/notes", url.Values{"text": {"  "}})
	wantStatus(t, empty, 422)
	wantBody(t, empty, "Write the note", `aria-invalid="true"`)
	added := ana.post(base+"/entries/"+id+"/notes", url.Values{"text": {"Thanks <3"}})
	wantStatus(t, added, 303)
	page := ana.follow(added)
	wantBody(t, page, "Note added", "Notes <span class=\"muted small\">(3)</span>", "Bought the washer", "Luis via agent", "Thanks <3", "Ana via web")

	// Ana owns the collection: she may delete Luis's notes; Luis sees Delete only on his own.
	notes, err := e.open.ListAnnotations(ctx, anaA, id)
	if err != nil || len(notes) != 3 {
		t.Fatalf("notes %v %v", notes, err)
	}
	luisPage := luis.get(base + "/entries/" + id)
	if n := strings.Count(luisPage.Body, "note-del"); n != 2 {
		t.Errorf("Luis sees %d delete buttons, want 2", n)
	}
	wantStatus(t, luis.post(base+"/entries/"+id+"/notes/"+notes[2].ID+"/delete", url.Values{}), 403)
	gone := ana.post(base+"/entries/"+id+"/notes/"+notes[0].ID+"/delete", url.Values{})
	wantStatus(t, gone, 303)
	wantNoBody(t, ana.follow(gone), "Bought the washer")

	// Feed row and filter.
	feed := ana.get(base)
	wantBody(t, feed, "assigned to <span class=\"entry-for\">Luis, Claude on laptop</span>", "2 notes", "Assigned to")
	wantBody(t, ana.get(base+"?assignee=agent:"+tok.ID), "Fix the sink")
	wantBody(t, ana.get(base+"?assignee=nobody"), "No entries match")
	wantBody(t, ana.get(base+"?assignee=me"), "No entries match")

	// Editing keeps the checked state and can clear the set.
	edit := ana.get(base + "/entries/" + id + "/edit")
	if !regexp.MustCompile(`value="agent:` + tok.ID + `" checked`).MatchString(edit.Body) {
		t.Errorf("agent not checked on edit")
	}
	cleared := ana.post(base+"/entries/"+id+"/edit", url.Values{"title": {"Fix the sink"}})
	wantStatus(t, cleared, 303)
	wantNoBody(t, ana.follow(cleared), "Claude on laptop")
}

// mustSecret creates a throwaway write token for a and returns its secret.
func mustSecret(t *testing.T, e *env, a core.Actor) string {
	t.Helper()
	_, s, err := e.open.CreateToken(context.Background(), a, core.CreateTokenInput{Name: "agent", Scope: core.ScopeWrite})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestAttachmentsInObjectStorage(t *testing.T) {
	st := objectstoretest.New()
	e := newEnvStore(t, true, 0, st)
	ana, eve := e.browser(), e.browser()
	ana.signup("Ana", "ana@example.com")
	eve.signup("Eve", "eve@example.com")
	slug := e.shared(ana, "Casa", "viewer")
	actor := e.coreActor("ana@example.com")
	en, err := e.open.CreateEntry(context.Background(), actor, e.collID(actor, slug), core.CreateEntryInput{Type: "note", Title: "Photos"})
	if err != nil {
		t.Fatal(err)
	}
	base := "/app/c/" + slug + "/entries/" + en.ID
	wantStatus(t, ana.upload(base+"/attachments", "pic.png", "image/png", pngBytes), 303)
	atts, _ := e.open.ListAttachments(context.Background(), actor, en.ID)
	if len(atts) != 1 || st.Len() != 1 {
		t.Fatalf("attachments %d, objects %d", len(atts), st.Len())
	}
	png := atts[0]
	r := ana.get("/files/" + png.ID)
	wantStatus(t, r, 200)
	if r.Body != string(pngBytes) || r.Header.Get("Content-Type") != "image/png" || r.Header.Get("X-Content-Type-Options") != "nosniff" ||
		!strings.HasPrefix(r.Header.Get("Content-Disposition"), "inline") || r.Header.Get("Content-Length") != strconv.Itoa(len(pngBytes)) {
		t.Errorf("object download: %v", r.Header)
	}
	wantBody(t, ana.get(base), "pic.png")
	wantStatus(t, eve.get("/files/"+png.ID), 404)

	st.SetDown(true)
	wantStatus(t, ana.get("/files/"+png.ID), 503)
	up := ana.upload(base+"/attachments", "new.png", "image/png", pngBytes)
	wantStatus(t, up, 303)
	wantBody(t, ana.follow(up), "temporarily unavailable")
	wantBody(t, ana.get(base), "pic.png") // the entry page still renders
	if atts, _ := e.open.ListAttachments(context.Background(), actor, en.ID); len(atts) != 1 {
		t.Errorf("attachment created during outage: %d", len(atts))
	}
}
