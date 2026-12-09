package mcpserver

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Dash-AI-Tools/memi/internal/core"
	"github.com/Dash-AI-Tools/memi/internal/objectstore/objectstoretest"
	"github.com/Dash-AI-Tools/memi/internal/testdb"
)

type env struct {
	t      *testing.T
	svc    *core.Service
	ts     *httptest.Server
	user   core.Actor
	write  string // write token secret
	read   string // read token secret
	wtoken core.Actor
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
	_, w, err := svc.CreateToken(context.Background(), actor, core.CreateTokenInput{Name: "claude-laptop", Scope: core.ScopeWrite})
	if err != nil {
		t.Fatal(err)
	}
	_, r, err := svc.CreateToken(context.Background(), actor, core.CreateTokenInput{Name: "reader", Scope: core.ScopeRead})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	h := New(svc, "test")
	mux.Handle("/mcp", h)
	mux.Handle("/mcp/", h)
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return &env{t: t, svc: svc, ts: ts, user: actor, write: w, read: r}
}

type bearerTransport struct{ token string }

func (b bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	if b.token != "" {
		r.Header.Set("Authorization", "Bearer "+b.token)
	}
	return http.DefaultTransport.RoundTrip(r)
}

func (e *env) connect(token string) *mcp.ClientSession {
	e.t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:   e.ts.URL + "/mcp",
		HTTPClient: &http.Client{Transport: bearerTransport{token}},
	}, nil)
	if err != nil {
		e.t.Fatalf("connect: %v", err)
	}
	e.t.Cleanup(func() { _ = cs.Close() })
	return cs
}

// call invokes a tool and returns the result; it fails the test on protocol errors.
func call(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: protocol error: %v", name, err)
	}
	return res
}

func text(res *mcp.CallToolResult) string {
	var sb strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			sb.WriteString(tc.Text)
		}
	}
	return sb.String()
}

// ok asserts success and decodes the structured content into v.
func ok(t *testing.T, res *mcp.CallToolResult, v any) {
	t.Helper()
	if res.IsError {
		t.Fatalf("tool error: %s", text(res))
	}
	b, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("decode %s: %v", b, err)
	}
}

func TestUnauthorized(t *testing.T) {
	e := newEnv(t)
	for _, tok := range []string{"", "memi_bogus"} {
		req, _ := http.NewRequest("POST", e.ts.URL+"/mcp", strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 401 {
			t.Errorf("token %q: status %d, want 401", tok, resp.StatusCode)
		}
		if !strings.HasPrefix(resp.Header.Get("WWW-Authenticate"), "Bearer") {
			t.Errorf("token %q: WWW-Authenticate = %q", tok, resp.Header.Get("WWW-Authenticate"))
		}
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "1"}, nil)
	if _, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: e.ts.URL + "/mcp"}, nil); err == nil {
		t.Error("connect without token succeeded")
	}
}

func TestToolsListAndInstructions(t *testing.T) {
	e := newEnv(t)
	cs := e.connect(e.write)
	if ins := cs.InitializeResult().Instructions; !strings.Contains(ins, "whoami") || !strings.Contains(ins, "list_types") {
		t.Errorf("instructions missing guidance: %q", ins)
	}
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"whoami", "list_collections", "create_collection", "list_types", "save_type", "remember", "search", "get_entry", "update_entry",
		"delete_entry", "attach_file", "annotate", "delete_annotation", "aggregate", "list_dashboards", "get_dashboard", "save_dashboard"}
	got := map[string]*mcp.Tool{}
	for _, tool := range res.Tools {
		got[tool.Name] = tool
		if tool.Description == "" || tool.InputSchema == nil {
			t.Errorf("tool %s lacks description or schema", tool.Name)
		}
	}
	if len(got) != len(want) {
		t.Errorf("got %d tools, want %d", len(got), len(want))
	}
	for _, n := range want {
		if got[n] == nil {
			t.Errorf("missing tool %s", n)
		}
	}
	// Every input property must be described.
	for n, tool := range got {
		b, _ := json.Marshal(tool.InputSchema)
		var s map[string]any
		_ = json.Unmarshal(b, &s)
		checkDescribed(t, n, s)
	}
}

func checkDescribed(t *testing.T, path string, s map[string]any) {
	props, _ := s["properties"].(map[string]any)
	for k, v := range props {
		m, _ := v.(map[string]any)
		if m["description"] == nil {
			t.Errorf("%s.%s has no description", path, k)
		}
		if items, ok := m["items"].(map[string]any); ok && items["properties"] != nil {
			checkDescribed(t, path+"."+k+"[]", items)
		}
		if m["properties"] != nil {
			checkDescribed(t, path+"."+k, m)
		}
	}
}

func TestWhoamiAndTypes(t *testing.T) {
	e := newEnv(t)
	cs := e.connect(e.write)
	var who whoamiOut
	ok(t, call(t, cs, "whoami", nil), &who)
	if who.Name != "Ana" || who.Scope != "write" || who.TokenName != "claude-laptop" || len(who.Collections) != 1 || who.DefaultCollection == "" {
		t.Errorf("whoami = %+v", who)
	}
	var cols collectionsOut
	ok(t, call(t, cs, "list_collections", nil), &cols)
	if len(cols.Collections) != 1 || len(cols.Collections[0].Members) != 1 || cols.Collections[0].Currency != "EUR" {
		t.Errorf("collections = %+v", cols)
	}
	var ts typesOut
	res := call(t, cs, "list_types", map[string]any{"collection": who.DefaultCollection})
	ok(t, res, &ts)
	var expense *typeOut
	for i := range ts.Types {
		if ts.Types[i].Key == "expense" {
			expense = &ts.Types[i]
		}
	}
	if expense == nil || len(expense.Fields) == 0 || ts.Currency != "EUR" {
		t.Fatalf("types = %+v", ts)
	}
	if !strings.Contains(text(res), "expense") {
		t.Errorf("text rendering lacks types: %s", text(res))
	}
}

func TestRememberSearchUpdateGet(t *testing.T) {
	e := newEnv(t)
	cs := e.connect(e.write)
	var made entryOut
	res := call(t, cs, "remember", map[string]any{"type": "expense", "title": "Pharmacy",
		"data": map[string]any{"amount": 23.1, "category": "health", "paid_by": "me"}, "tags": []string{"Health"}})
	ok(t, res, &made)
	if made.ID == "" || made.TokenName != "claude-laptop" || made.Author != "Ana" || made.Tags[0] != "health" {
		t.Fatalf("remember = %+v", made)
	}
	if !strings.Contains(text(res), made.ID) {
		t.Errorf("text should contain id: %s", text(res))
	}

	var found searchOut
	ok(t, call(t, cs, "search", map[string]any{"query": "pharmacy", "types": []string{"expense"},
		"where": []map[string]any{{"field": "amount", "op": "gt", "value": 20}}}), &found)
	if found.Total != 1 || found.Entries[0].ID != made.ID {
		t.Fatalf("search = %+v", found)
	}

	var upd entryOut
	ok(t, call(t, cs, "update_entry", map[string]any{"id": made.ID, "title": "Pharmacy (paid)",
		"data": map[string]any{"amount": 25.5}, "tags": []string{"health", "refund"}}), &upd)
	var got entryOut
	ok(t, call(t, cs, "get_entry", map[string]any{"id": made.ID}), &got)
	if got.Title != "Pharmacy (paid)" || got.Data["amount"] != 25.5 || got.Data["category"] != "health" || len(got.Tags) != 2 {
		t.Fatalf("get_entry = %+v", got)
	}

	// long body is excerpted in search but whole in get_entry
	long := strings.Repeat("x", 800)
	var big entryOut
	ok(t, call(t, cs, "remember", map[string]any{"type": "note", "title": "Long", "body": long}), &big)
	var s2 searchOut
	ok(t, call(t, cs, "search", map[string]any{"query": "long", "types": []string{"note"}}), &s2)
	if len(s2.Entries) != 1 || len([]rune(s2.Entries[0].Body)) > 500 {
		t.Errorf("excerpt not applied: %d", len([]rune(s2.Entries[0].Body)))
	}
	var full entryOut
	ok(t, call(t, cs, "get_entry", map[string]any{"id": big.ID}), &full)
	if len(full.Body) != 800 {
		t.Errorf("full body = %d", len(full.Body))
	}

	var del deletedOut
	ok(t, call(t, cs, "delete_entry", map[string]any{"id": big.ID}), &del)
	if r := call(t, cs, "get_entry", map[string]any{"id": big.ID}); !r.IsError {
		t.Error("deleted entry still found")
	}
}

func TestAggregateAndDashboards(t *testing.T) {
	e := newEnv(t)
	cs := e.connect(e.write)
	for _, x := range []struct {
		t   string
		amt float64
		cat string
	}{{"A", 10, "health"}, {"B", 5.5, "health"}, {"C", 20, "groceries"}} {
		if r := call(t, cs, "remember", map[string]any{"type": "expense", "title": x.t, "data": map[string]any{"amount": x.amt, "category": x.cat}}); r.IsError {
			t.Fatal(text(r))
		}
	}
	var agg aggregateOut
	res := call(t, cs, "aggregate", map[string]any{"op": "sum", "field": "amount", "types": []string{"expense"},
		"range": "this_month", "group_by": "category"})
	ok(t, res, &agg)
	if agg.Total != 35.5 || agg.Currency != "EUR" || len(agg.Groups) != 2 {
		t.Fatalf("aggregate = %+v", agg)
	}
	if !strings.Contains(text(res), "EUR") {
		t.Errorf("text = %s", text(res))
	}

	var ds dashboardsOut
	ok(t, call(t, cs, "list_dashboards", nil), &ds)
	var overview *dashboardInfo
	for i := range ds.Dashboards {
		if ds.Dashboards[i].Name == "Overview" {
			overview = &ds.Dashboards[i]
		}
	}
	if overview == nil {
		t.Fatalf("dashboards = %+v", ds)
	}
	var dash dashboardResultOut
	ok(t, call(t, cs, "get_dashboard", map[string]any{"id": overview.ID, "range": "this_month"}), &dash)
	if len(dash.Views) != len(overview.Views) || len(dash.Views) == 0 {
		t.Errorf("dashboard = %+v", dash)
	}

	var saved dashboardOut
	ok(t, call(t, cs, "save_dashboard", map[string]any{"name": "Spending", "views": []map[string]any{
		{"title": "By category", "kind": "breakdown", "filter": map[string]any{"types": []string{"expense"}, "range": "this_month"},
			"op": "sum", "field": "amount", "group_by": "category"},
	}}), &saved)
	if saved.ID == "" || len(saved.Views) != 1 {
		t.Fatalf("save_dashboard = %+v", saved)
	}
	var computed dashboardResultOut
	ok(t, call(t, cs, "get_dashboard", map[string]any{"id": saved.ID}), &computed)
	if computed.Views[0].Value != 35.5 || len(computed.Views[0].Groups) != 2 {
		t.Errorf("computed = %+v", computed.Views[0])
	}
	// replace by id
	ok(t, call(t, cs, "save_dashboard", map[string]any{"id": saved.ID, "name": "Spending 2", "views": []map[string]any{}}), &saved)
	if saved.Name != "Spending 2" || len(saved.Views) != 0 {
		t.Errorf("replace = %+v", saved)
	}
}

func TestSaveTypeAndAttach(t *testing.T) {
	e := newEnv(t)
	cs := e.connect(e.write)
	var ty typeOut
	ok(t, call(t, cs, "save_type", map[string]any{"key": "pet_vet", "name": "Vet visit", "date_field": "when",
		"fields": []map[string]any{
			{"key": "when", "kind": "date", "required": true},
			{"key": "pet", "kind": "select", "options": []string{"Luna", "Max"}},
			{"key": "cost", "kind": "money"},
		}}), &ty)
	if ty.Key != "pet_vet" || len(ty.Fields) != 3 || ty.DateField != "when" {
		t.Fatalf("save_type = %+v", ty)
	}
	// replace
	ok(t, call(t, cs, "save_type", map[string]any{"key": "pet_vet", "name": "Vet", "fields": []map[string]any{}}), &ty)
	if ty.Name != "Vet" || len(ty.Fields) != 0 {
		t.Errorf("replace = %+v", ty)
	}
	if r := call(t, cs, "save_type", map[string]any{"key": "Bad Key", "name": "x", "fields": []map[string]any{}}); !r.IsError {
		t.Error("invalid key accepted")
	}

	var ent entryOut
	ok(t, call(t, cs, "remember", map[string]any{"type": "note", "title": "Receipt"}), &ent)
	content := []byte("%PDF-1.4 fake receipt")
	var att attachmentOut
	ok(t, call(t, cs, "attach_file", map[string]any{"entry_id": ent.ID, "filename": "receipt.pdf",
		"content_base64": base64.StdEncoding.EncodeToString(content), "content_type": "application/pdf"}), &att)
	if att.ID == "" || att.SizeBytes != int64(len(content)) || !strings.Contains(att.URL, att.ID) {
		t.Fatalf("attach = %+v", att)
	}
	var got entryOut
	ok(t, call(t, cs, "get_entry", map[string]any{"id": ent.ID}), &got)
	if got.AttachmentCount != 1 || len(got.Attachments) != 1 || got.Attachments[0].Filename != "receipt.pdf" {
		t.Errorf("get_entry attachments = %+v", got)
	}
	if r := call(t, cs, "attach_file", map[string]any{"entry_id": ent.ID, "filename": "x", "content_base64": "!!!"}); !r.IsError {
		t.Error("bad base64 accepted")
	}
	huge := base64.StdEncoding.EncodeToString(make([]byte, 2<<20))
	if r := call(t, cs, "attach_file", map[string]any{"entry_id": ent.ID, "filename": "big.bin", "content_base64": huge}); !r.IsError {
		t.Error("oversized file accepted")
	}
}

func TestToolErrors(t *testing.T) {
	e := newEnv(t)
	cs := e.connect(e.write)
	r := call(t, cs, "remember", map[string]any{"type": "expenses", "title": "x"})
	if !r.IsError || !strings.Contains(text(r), "expense") || !strings.Contains(text(r), "note") {
		t.Errorf("unknown type error should list valid keys: %v %s", r.IsError, text(r))
	}
	r = call(t, cs, "remember", map[string]any{"type": "expense", "title": "x", "data": map[string]any{"category": "health"}})
	if !r.IsError || !strings.Contains(text(r), "amount") {
		t.Errorf("missing field error: %s", text(r))
	}
	r = call(t, cs, "get_entry", map[string]any{"id": "not-a-uuid"})
	if !r.IsError {
		t.Error("bad id should be a tool error")
	}
	r = call(t, cs, "remember", map[string]any{"title": "no type"})
	if !r.IsError {
		t.Error("missing required param should be a tool error")
	}

	ro := e.connect(e.read)
	r = call(t, ro, "remember", map[string]any{"type": "note", "title": "x"})
	if !r.IsError || !strings.Contains(text(r), "read-only") {
		t.Errorf("read-only error: %s", text(r))
	}
	var s searchOut
	ok(t, call(t, ro, "search", nil), &s) // reads still work
}

func TestAnnotateAndAssign(t *testing.T) {
	e := newEnv(t)
	cs := e.connect(e.write)
	var made entryOut
	ok(t, call(t, cs, "remember", map[string]any{"type": "task", "title": "Book the vet",
		"assignees": []string{"me", "agent:me"}}), &made)
	if len(made.Assignees) != 2 || made.Assignees[0].Kind != "person" || made.Assignees[1].Name != "claude-laptop" ||
		made.Assignees[1].Owner != "Ana" || !strings.HasPrefix(made.Assignees[1].Ref, "agent:") {
		t.Fatalf("assignees = %+v", made.Assignees)
	}

	var n1, n2 annotationOut
	ok(t, call(t, cs, "annotate", map[string]any{"entry_id": made.ID, "text": "Called, no answer"}), &n1)
	ok(t, call(t, cs, "annotate", map[string]any{"entry_id": made.ID, "text": "Booked for Friday"}), &n2)
	if n1.TokenName != "claude-laptop" || n1.Author != "Ana" || n2.Text != "Booked for Friday" {
		t.Fatalf("notes = %+v %+v", n1, n2)
	}

	res := call(t, cs, "get_entry", map[string]any{"id": made.ID})
	var got entryOut
	ok(t, res, &got)
	if got.AnnotationCount != 2 || len(got.Annotations) != 2 || got.Annotations[0].ID != n1.ID {
		t.Fatalf("get_entry = %+v", got)
	}
	if tx := text(res); !strings.Contains(tx, "Booked for Friday") || !strings.Contains(tx, "assigned to: Ana, claude-laptop (agent of Ana)") {
		t.Errorf("text = %s", tx)
	}

	var found searchOut
	ok(t, call(t, cs, "search", map[string]any{"assignee": "agent:me"}), &found)
	if found.Total != 1 || found.Entries[0].AnnotationCount != 2 || len(found.Entries[0].Annotations) != 0 {
		t.Fatalf("search = %+v", found)
	}
	ok(t, call(t, cs, "search", map[string]any{"assignee": "nobody"}), &found)
	if found.Total != 0 {
		t.Fatalf("nobody = %+v", found)
	}

	var upd entryOut
	ok(t, call(t, cs, "update_entry", map[string]any{"id": made.ID, "assignees": []string{}}), &upd)
	if len(upd.Assignees) != 0 {
		t.Fatalf("cleared = %+v", upd.Assignees)
	}
	if r := call(t, cs, "update_entry", map[string]any{"id": made.ID, "assignees": []string{"agent:nobody-here"}}); !r.IsError ||
		!strings.Contains(text(r), "claude-laptop (Ana)") {
		t.Errorf("unknown agent: %s", text(r))
	}

	var cols collectionsOut
	ok(t, call(t, cs, "list_collections", nil), &cols)
	if len(cols.Collections[0].Agents) != 2 {
		t.Errorf("agents = %+v", cols.Collections[0].Agents)
	}

	var del deletedOut
	ok(t, call(t, cs, "delete_annotation", map[string]any{"id": n1.ID}), &del)
	if r := call(t, e.connect(e.read), "annotate", map[string]any{"entry_id": made.ID, "text": "x"}); !r.IsError {
		t.Error("read token annotated")
	}
	ok(t, call(t, cs, "get_entry", map[string]any{"id": made.ID}), &got)
	if got.AnnotationCount != 1 {
		t.Errorf("after delete = %d", got.AnnotationCount)
	}
}

func TestCreateCollection(t *testing.T) {
	e := newEnv(t)
	cs := e.connect(e.write)
	var before whoamiOut
	ok(t, call(t, cs, "whoami", nil), &before)

	res := call(t, cs, "create_collection", map[string]any{"name": "Family trip", "description": "Summer 2027"})
	var c collectionOut
	ok(t, res, &c)
	if c.ID == "" || c.Slug != "family-trip" || c.Role != "owner" || c.Timezone != "Europe/Madrid" ||
		c.Currency != "EUR" || c.Description != "Summer 2027" || c.Personal {
		t.Fatalf("create_collection = %+v", c)
	}
	if !strings.Contains(text(res), "family-trip") {
		t.Errorf("text = %s", text(res))
	}

	var cols collectionsOut
	ok(t, call(t, cs, "list_collections", nil), &cols)
	found := false
	for _, col := range cols.Collections {
		found = found || col.ID == c.ID
	}
	if !found {
		t.Fatalf("new collection not listed: %+v", cols)
	}
	var types typesOut
	ok(t, call(t, cs, "list_types", map[string]any{"collection": c.Slug}), &types)
	if len(types.Types) == 0 {
		t.Error("new collection has no built-in types")
	}
	var dash dashboardsOut
	ok(t, call(t, cs, "list_dashboards", map[string]any{"collection": c.Slug}), &dash)
	if len(dash.Dashboards) != 1 || dash.Dashboards[0].Name != "Overview" {
		t.Errorf("dashboards = %+v", dash.Dashboards)
	}
	var ty typeOut
	ok(t, call(t, cs, "save_type", map[string]any{"collection": c.Slug, "key": "flight", "name": "Flight",
		"fields": []map[string]any{{"key": "number", "kind": "text"}}}), &ty)

	var after whoamiOut
	ok(t, call(t, cs, "whoami", nil), &after)
	if after.DefaultCollection != before.DefaultCollection {
		t.Errorf("default collection changed: %s -> %s", before.DefaultCollection, after.DefaultCollection)
	}

	// Explicit settings and slug uniqueness.
	ok(t, call(t, cs, "create_collection", map[string]any{"name": "Family trip", "timezone": "America/New_York", "currency": "usd"}), &c)
	if c.Slug != "family-trip-2" || c.Timezone != "America/New_York" || c.Currency != "USD" {
		t.Errorf("second collection = %+v", c)
	}

	r := call(t, cs, "create_collection", map[string]any{"name": "  ", "timezone": "Mars/Base", "currency": "EURO"})
	if !r.IsError || !strings.Contains(text(r), "name") || !strings.Contains(text(r), "timezone") || !strings.Contains(text(r), "currency") {
		t.Errorf("validation error = %s", text(r))
	}
	r = call(t, e.connect(e.read), "create_collection", map[string]any{"name": "Nope"})
	if !r.IsError || !strings.Contains(text(r), "read-only") {
		t.Errorf("read token error = %s", text(r))
	}
	ok(t, call(t, cs, "list_collections", nil), &cols)
	if len(cols.Collections) != 3 { // personal + two created
		t.Errorf("collections after failures = %d", len(cols.Collections))
	}
}

func TestAttachImageToObjectStorage(t *testing.T) {
	st := objectstoretest.New()
	e := newEnvStore(t, st)
	cs := e.connect(e.write)
	var ent entryOut
	ok(t, call(t, cs, "remember", map[string]any{"type": "note", "title": "Whiteboard"}), &ent)
	img := []byte("\xff\xd8\xff\xe0 fake jpeg bytes")
	res := call(t, cs, "attach_file", map[string]any{"entry_id": ent.ID, "filename": "board.jpg",
		"content_base64": base64.StdEncoding.EncodeToString(img)})
	var att attachmentOut
	ok(t, res, &att)
	if att.ContentType != "image/jpeg" || att.SizeBytes != int64(len(img)) || att.URL != "http://memi.test/files/"+att.ID || st.Len() != 1 {
		t.Fatalf("attach = %+v, objects %d", att, st.Len())
	}
	get := call(t, cs, "get_entry", map[string]any{"id": ent.ID})
	var got entryOut
	ok(t, get, &got)
	if len(got.Attachments) != 1 || got.Attachments[0].URL != att.URL {
		t.Fatalf("get_entry = %+v", got.Attachments)
	}
	b, _ := json.Marshal(get.StructuredContent)
	if s := string(b) + text(get) + text(res); strings.Contains(s, "attachments/") || strings.Contains(s, "storage") {
		t.Errorf("storage details leaked: %s", s)
	}

	st.SetDown(true)
	r := call(t, cs, "attach_file", map[string]any{"entry_id": ent.ID, "filename": "b.png",
		"content_base64": base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\nxx"))})
	if !r.IsError || !strings.Contains(text(r), "temporarily unavailable") {
		t.Errorf("outage error = %v %s", r.IsError, text(r))
	}
	ok(t, call(t, cs, "get_entry", map[string]any{"id": ent.ID}), &got)
	if got.AttachmentCount != 1 {
		t.Errorf("attachments after outage = %d", got.AttachmentCount)
	}
}
