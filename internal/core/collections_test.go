package core

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestPersonalCollectionSeeded(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	_, actor := newUser(t, s, "Ana")
	p, err := s.ResolveCollection(ctx, actor, "")
	mustOK(t, err)
	if !p.IsPersonal {
		t.Fatal("default must be the personal collection")
	}

	_, _, err = s.CreateInvite(ctx, actor, p.ID, RoleEditor)
	mustKind(t, err, Forbidden)
	if !strings.Contains(err.Error(), "private") {
		t.Fatalf("explain privacy: %v", err)
	}
	mustKind(t, s.DeleteCollection(ctx, actor, p.ID, p.Name), Forbidden)
	mustKind(t, s.LeaveCollection(ctx, actor, p.ID), Forbidden)
	mustKind(t, s.SetMemberRole(ctx, actor, p.ID, actor.UserID, RoleEditor), Forbidden)

	// exactly one personal collection per user (DB constraint)
	_, err = s.pool.Exec(ctx, `INSERT INTO collections (slug, name, is_personal, created_by) VALUES ('dup', 'dup', true, $1)`, actor.UserID)
	if err == nil {
		t.Fatal("second personal collection must violate the unique index")
	}
}

func TestSeededTypesAndDashboard(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	_, actor := newUser(t, s, "Ana")
	c, err := s.CreateCollection(ctx, actor, CreateCollectionInput{Name: "Casa"})
	mustOK(t, err)

	rows, err := s.pool.Query(ctx, `SELECT key, name, date_field, fields, position FROM entry_types WHERE collection_id = $1 ORDER BY position`, c.ID)
	mustOK(t, err)
	defer rows.Close()
	type row struct {
		Key, Name, DateField string
		Fields               []FieldDef
	}
	var got []row
	for rows.Next() {
		var r row
		var raw []byte
		var pos int
		mustOK(t, rows.Scan(&r.Key, &r.Name, &r.DateField, &raw, &pos))
		mustOK(t, json.Unmarshal(raw, &r.Fields))
		got = append(got, r)
	}
	f := func(key, label string, kind FieldKind, req bool, opts ...string) FieldDef {
		return FieldDef{Key: key, Label: label, Kind: kind, Required: req, Options: opts}
	}
	want := []row{
		{"note", "Note", "", []FieldDef{}},
		{"event", "Event", "starts_at", []FieldDef{f("starts_at", "Starts", KindDateTime, true), f("ends_at", "Ends", KindDateTime, false), f("location", "Location", KindText, false)}},
		{"reminder", "Reminder", "remind_at", []FieldDef{f("remind_at", "Remind at", KindDateTime, true), f("done", "Done", KindBoolean, false)}},
		{"task", "Task", "due", []FieldDef{f("due", "Due", KindDate, false), f("done", "Done", KindBoolean, false), f("assignee", "Assignee", KindPerson, false)}},
		{"goal", "Goal", "target_date", []FieldDef{f("target_date", "Target date", KindDate, false), f("progress", "Progress", KindNumber, false), f("status", "Status", KindSelect, false, "active", "achieved", "dropped")}},
		{"expense", "Expense", "spent_on", []FieldDef{f("amount", "Amount", KindMoney, true),
			f("category", "Category", KindSelect, false, "groceries", "housing", "utilities", "transport", "health", "dining", "entertainment", "shopping", "travel", "other"),
			f("paid_by", "Paid by", KindPerson, false), f("spent_on", "Spent on", KindDate, false)}},
		{"debt", "Debt", "due", []FieldDef{f("amount", "Amount", KindMoney, true), f("owed_by", "Owed by", KindText, false), f("owed_to", "Owed to", KindText, false),
			f("due", "Due", KindDate, false), f("settled", "Settled", KindBoolean, false)}},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d types", len(got))
	}
	for i := range want {
		if got[i].Key != want[i].Key || got[i].Name != want[i].Name || got[i].DateField != want[i].DateField || !reflect.DeepEqual(got[i].Fields, want[i].Fields) {
			t.Errorf("type %d mismatch:\n got  %+v\n want %+v", i, got[i], want[i])
		}
	}

	var name string
	var raw []byte
	mustOK(t, s.pool.QueryRow(ctx, `SELECT name, views FROM dashboards WHERE collection_id = $1`, c.ID).Scan(&name, &raw))
	if name != "Overview" {
		t.Fatal(name)
	}
	var views []View
	mustOK(t, json.Unmarshal(raw, &views))
	titles := []string{}
	for _, v := range views {
		titles = append(titles, v.Title)
	}
	if !reflect.DeepEqual(titles, []string{"Coming up", "Spent this month", "Spending by category", "Open debts", "Goals", "Recent notes"}) {
		t.Fatalf("titles %v", titles)
	}
	cu, spent, by, debts, goals, notes := views[0], views[1], views[2], views[3], views[4], views[5]
	if cu.Kind != "list" || !reflect.DeepEqual(cu.Filter.Types, []string{"event", "reminder", "task"}) || cu.Filter.Range != "next_30d" ||
		cu.Filter.Sort != "date_asc" || len(cu.Filter.Where) != 1 || cu.Filter.Where[0] != (Where{"done", "neq", true}) {
		t.Errorf("coming up: %+v", cu)
	}
	if spent.Kind != "metric" || spent.Op != "sum" || spent.Field != "amount" || spent.Filter.Range != "this_month" || !reflect.DeepEqual(spent.Filter.Types, []string{"expense"}) {
		t.Errorf("spent: %+v", spent)
	}
	if by.Kind != "breakdown" || by.GroupBy != "category" || by.Op != "sum" || by.Field != "amount" || by.Filter.Range != "this_month" {
		t.Errorf("by category: %+v", by)
	}
	if debts.Kind != "table" || !reflect.DeepEqual(debts.Columns, []string{"title", "amount", "owed_by", "owed_to", "due"}) ||
		debts.Filter.Where[0] != (Where{"settled", "neq", true}) {
		t.Errorf("debts: %+v", debts)
	}
	if goals.Kind != "table" || goals.Filter.Where[0] != (Where{"status", "eq", "active"}) || !reflect.DeepEqual(goals.Filter.Types, []string{"goal"}) {
		t.Errorf("goals: %+v", goals)
	}
	if notes.Kind != "list" || notes.Filter.Sort != "date_desc" || !reflect.DeepEqual(notes.Filter.Types, []string{"note"}) {
		t.Errorf("notes: %+v", notes)
	}
	// stored JSON uses the documented key names
	var generic []map[string]any
	mustOK(t, json.Unmarshal(raw, &generic))
	for _, k := range []string{"title", "kind", "width", "filter"} {
		if _, ok := generic[0][k]; !ok {
			t.Errorf("view json missing %q", k)
		}
	}
}

func TestCreateSharedCollection(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	_, ana := newUser(t, s, "Ana")

	c, err := s.CreateCollection(ctx, ana, CreateCollectionInput{Name: "Casa", Description: "Household"})
	mustOK(t, err)
	if c.Slug != "casa" || c.Role != RoleOwner || c.IsPersonal || c.Timezone != "Europe/Madrid" || c.Currency != "EUR" {
		t.Fatalf("%+v", c)
	}
	c2, err := s.CreateCollection(ctx, ana, CreateCollectionInput{Name: "Casa", Timezone: "America/New_York", Currency: "usd"})
	mustOK(t, err)
	if c2.Slug != "casa-2" || c2.Timezone != "America/New_York" || c2.Currency != "USD" {
		t.Fatalf("%+v", c2)
	}
	c3, err := s.CreateCollection(ctx, ana, CreateCollectionInput{Name: "¡Niños & Más!"})
	mustOK(t, err)
	if c3.Slug != "ninos-mas" {
		t.Fatalf("slug %q", c3.Slug)
	}

	for name, in := range map[string]CreateCollectionInput{
		"name": {Name: ""}, "timezone": {Name: "x", Timezone: "Mars/Base"}, "currency": {Name: "x", Currency: "dollars"},
	} {
		_, err := s.CreateCollection(ctx, ana, in)
		mustKind(t, err, Validation)
		if e, _ := AsError(err); e.Fields[name] == "" {
			t.Errorf("expected field %s: %v", name, err)
		}
	}
	var n int
	mustOK(t, s.pool.QueryRow(ctx, `SELECT count(*) FROM collections WHERE name = 'x'`).Scan(&n))
	if n != 0 {
		t.Fatal("failed creation must not leave rows")
	}
}

func TestRolesAndNonMemberAccess(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	_, ana := newUser(t, s, "Ana")
	luis, luisA := newUser(t, s, "Luis")
	_, eve := newUser(t, s, "Eve")
	casa, err := s.CreateCollection(ctx, ana, CreateCollectionInput{Name: "Casa"})
	mustOK(t, err)
	_, code, err := s.CreateInvite(ctx, ana, casa.ID, RoleViewer)
	mustOK(t, err)
	_, err = s.AcceptInvite(ctx, luisA, code)
	mustOK(t, err)

	// viewer: can read, cannot write
	_, err = s.Authorize(ctx, luisA, casa.ID, RoleViewer)
	mustOK(t, err)
	for _, min := range []Role{RoleEditor, RoleOwner} {
		_, err = s.Authorize(ctx, luisA, casa.ID, min)
		mustKind(t, err, Forbidden)
	}
	_, err = s.UpdateCollection(ctx, luisA, casa.ID, UpdateCollectionInput{Name: ptr("Mine")})
	mustKind(t, err, Forbidden)
	_, _, err = s.CreateInvite(ctx, luisA, casa.ID, RoleEditor)
	mustKind(t, err, Forbidden)

	// promoted to editor: editor but not owner
	mustOK(t, s.SetMemberRole(ctx, ana, casa.ID, luis.ID, RoleEditor))
	_, err = s.Authorize(ctx, luisA, casa.ID, RoleEditor)
	mustOK(t, err)
	_, err = s.Authorize(ctx, luisA, casa.ID, RoleOwner)
	mustKind(t, err, Forbidden)

	// non-member: not found for id, slug and malformed id; both reads and writes
	for _, ref := range []string{casa.ID, "casa", "Casa"} {
		_, err = s.GetCollection(ctx, eve, ref)
		mustKind(t, err, NotFound)
	}
	for _, min := range []Role{RoleViewer, RoleEditor, RoleOwner} {
		_, err = s.Authorize(ctx, eve, casa.ID, min)
		mustKind(t, err, NotFound)
	}
	_, err = s.Authorize(ctx, eve, "not-a-uuid", RoleViewer)
	mustKind(t, err, NotFound)
	_, err = s.Authorize(ctx, eve, "' OR 1=1 --", RoleViewer)
	mustKind(t, err, NotFound)
	_, err = s.ListMembers(ctx, eve, casa.ID)
	mustKind(t, err, NotFound)
	mustKind(t, s.DeleteCollection(ctx, eve, casa.ID, "Casa"), NotFound)
	mustKind(t, s.RemoveMember(ctx, eve, casa.ID, luis.ID), NotFound)
}

func TestLastOwnerProtected(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	ana, anaA := newUser(t, s, "Ana")
	luis, luisA := newUser(t, s, "Luis")
	casa, _ := s.CreateCollection(ctx, anaA, CreateCollectionInput{Name: "Casa"})
	_, code, _ := s.CreateInvite(ctx, anaA, casa.ID, RoleEditor)
	_, err := s.AcceptInvite(ctx, luisA, code)
	mustOK(t, err)

	mustKind(t, s.LeaveCollection(ctx, anaA, casa.ID), Conflict)
	mustKind(t, s.SetMemberRole(ctx, anaA, casa.ID, ana.ID, RoleEditor), Conflict)
	mustKind(t, s.SetMemberRole(ctx, anaA, casa.ID, ana.ID, "boss"), Validation)

	mustOK(t, s.SetMemberRole(ctx, anaA, casa.ID, luis.ID, RoleOwner))
	mustOK(t, s.SetMemberRole(ctx, anaA, casa.ID, ana.ID, RoleEditor)) // another owner exists now
	mustKind(t, s.LeaveCollection(ctx, luisA, casa.ID), Conflict)      // luis is the only owner now
	mustOK(t, s.LeaveCollection(ctx, anaA, casa.ID))                   // editors may leave
	_, err = s.GetCollection(ctx, anaA, "casa")
	mustKind(t, err, NotFound)
}

func TestInvitesFlow(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	_, ana := newUser(t, s, "Ana")
	luis, luisA := newUser(t, s, "Luis")
	_, eve := newUser(t, s, "Eve")
	casa, _ := s.CreateCollection(ctx, ana, CreateCollectionInput{Name: "Casa"})

	mustKindInvite := func(role Role) {
		_, _, err := s.CreateInvite(ctx, ana, casa.ID, role)
		mustKind(t, err, Validation)
	}
	mustKindInvite("owner")
	mustKindInvite("nonsense")

	inv, code, err := s.CreateInvite(ctx, ana, casa.ID, RoleEditor)
	mustOK(t, err)
	if len(code) < 30 || !strings.HasPrefix(s.InviteURL(code), "http://memi.test/invite/") {
		t.Fatalf("code %q url %q", code, s.InviteURL(code))
	}
	if d := inv.ExpiresAt.Sub(inv.CreatedAt).Hours(); d != 168 {
		t.Fatalf("invite ttl %vh", d)
	}
	var n int
	mustOK(t, s.pool.QueryRow(ctx, `SELECT count(*) FROM invites WHERE code_hash = $1`, hashSecret(code)).Scan(&n))
	if n != 1 {
		t.Fatal("invite stored hashed")
	}
	prev, err := s.InviteInfo(ctx, code)
	mustOK(t, err)
	if prev.CollectionName != "Casa" || prev.Role != RoleEditor || prev.InvitedBy != "Ana" {
		t.Fatalf("%+v", prev)
	}

	// pending list is owners-only
	list, err := s.ListInvites(ctx, ana, casa.ID)
	mustOK(t, err)
	if len(list) != 1 || list[0].ID != inv.ID {
		t.Fatalf("%+v", list)
	}

	// join
	joined, err := s.AcceptInvite(ctx, luisA, code)
	mustOK(t, err)
	if joined.ID != casa.ID || joined.Role != RoleEditor {
		t.Fatalf("%+v", joined)
	}
	members, err := s.ListMembers(ctx, luisA, casa.ID)
	mustOK(t, err)
	if len(members) != 2 || members[0].Role != RoleOwner || members[1].UserID != luis.ID {
		t.Fatalf("%+v", members)
	}
	// single use
	_, err = s.AcceptInvite(ctx, eve, code)
	mustKind(t, err, NotFound)
	_, err = s.InviteInfo(ctx, code)
	mustKind(t, err, NotFound)
	list, _ = s.ListInvites(ctx, ana, casa.ID)
	if len(list) != 0 {
		t.Fatal("used invite must leave the pending list")
	}

	// expired
	_, code2, _ := s.CreateInvite(ctx, ana, casa.ID, RoleViewer)
	_, err = s.pool.Exec(ctx, `UPDATE invites SET expires_at = now() - interval '1 second' WHERE used_at IS NULL`)
	mustOK(t, err)
	_, err = s.AcceptInvite(ctx, eve, code2)
	mustKind(t, err, NotFound)
	if _, err := s.GetCollection(ctx, eve, "casa"); !IsKind(err, NotFound) {
		t.Fatal("expired invite must not grant membership")
	}

	// revoked
	inv3, code3, _ := s.CreateInvite(ctx, ana, casa.ID, RoleViewer)
	mustOK(t, s.RevokeInvite(ctx, ana, casa.ID, inv3.ID))
	_, err = s.AcceptInvite(ctx, eve, code3)
	mustKind(t, err, NotFound)
	mustKind(t, s.RevokeInvite(ctx, ana, casa.ID, inv3.ID), NotFound)
	mustKind(t, s.RevokeInvite(ctx, ana, casa.ID, "garbage"), NotFound)

	// garbage codes
	_, err = s.AcceptInvite(ctx, eve, "garbage")
	mustKind(t, err, NotFound)

	// already a member: invite is not consumed
	_, code4, _ := s.CreateInvite(ctx, ana, casa.ID, RoleViewer)
	_, err = s.AcceptInvite(ctx, luisA, code4)
	mustOK(t, err)
	if _, err := s.InviteInfo(ctx, code4); err != nil {
		t.Fatal("invite should remain valid when the member was already in")
	}
	// existing role unchanged
	c, _ := s.GetCollection(ctx, luisA, "casa")
	if c.Role != RoleEditor {
		t.Fatalf("role changed to %s", c.Role)
	}
}

func TestMemberManagement(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	_, ana := newUser(t, s, "Ana")
	luis, luisA := newUser(t, s, "Luis")
	casa, _ := s.CreateCollection(ctx, ana, CreateCollectionInput{Name: "Casa"})
	_, code, _ := s.CreateInvite(ctx, ana, casa.ID, RoleEditor)
	_, err := s.AcceptInvite(ctx, luisA, code)
	mustOK(t, err)
	_, tokenSecret, err := s.CreateToken(ctx, luisA, CreateTokenInput{Name: "luis agent", DefaultCollection: "casa"})
	mustOK(t, err)

	mustKind(t, s.RemoveMember(ctx, ana, casa.ID, ana.UserID), Validation)
	mustKind(t, s.RemoveMember(ctx, luisA, casa.ID, ana.UserID), Forbidden)
	mustKind(t, s.RemoveMember(ctx, ana, casa.ID, "nope"), NotFound)
	mustOK(t, s.RemoveMember(ctx, ana, casa.ID, luis.ID))

	_, err = s.GetCollection(ctx, luisA, "casa")
	mustKind(t, err, NotFound)
	mustKind(t, s.RemoveMember(ctx, ana, casa.ID, luis.ID), NotFound)

	// a token whose default collection is no longer accessible falls back to personal
	a, err := s.AuthenticateToken(ctx, tokenSecret)
	mustOK(t, err)
	c, err := s.ResolveCollection(ctx, a, "")
	mustOK(t, err)
	if !c.IsPersonal {
		t.Fatalf("expected personal fallback, got %s", c.Name)
	}
}

func TestUpdateAndDeleteCollection(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	_, ana := newUser(t, s, "Ana")
	casa, _ := s.CreateCollection(ctx, ana, CreateCollectionInput{Name: "Casa"})

	got, err := s.UpdateCollection(ctx, ana, casa.ID, UpdateCollectionInput{Name: ptr("Casa Luna"), Description: ptr("Our home"), Timezone: ptr("Asia/Tokyo"), Currency: ptr("jpy")})
	mustOK(t, err)
	if got.Name != "Casa Luna" || got.Description != "Our home" || got.Timezone != "Asia/Tokyo" || got.Currency != "JPY" || got.Slug != "casa" {
		t.Fatalf("%+v", got)
	}
	if got.Location().String() != "Asia/Tokyo" {
		t.Fatal("Location()")
	}
	_, err = s.UpdateCollection(ctx, ana, casa.ID, UpdateCollectionInput{Timezone: ptr("Nowhere/Land")})
	mustKind(t, err, Validation)
	_, err = s.UpdateCollection(ctx, ana, casa.ID, UpdateCollectionInput{Name: ptr(" ")})
	mustKind(t, err, Validation)

	mustKind(t, s.DeleteCollection(ctx, ana, casa.ID, "casa"), Validation) // exact name required
	mustOK(t, s.DeleteCollection(ctx, ana, casa.ID, "Casa Luna"))
	var n int
	mustOK(t, s.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM entry_types) + (SELECT count(*) FROM dashboards WHERE collection_id=$1) + (SELECT count(*) FROM collection_members WHERE collection_id=$1)`, casa.ID).Scan(&n))
	// only the personal collection's 7 types remain
	if n != 7 {
		t.Fatalf("cascade left %d rows (want 7 from the personal collection)", n)
	}
	_, err = s.GetCollection(ctx, ana, "casa")
	mustKind(t, err, NotFound)
}

func TestResolveCollectionByRef(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	_, ana := newUser(t, s, "Ana")
	casa, _ := s.CreateCollection(ctx, ana, CreateCollectionInput{Name: "Casa"})
	work, _ := s.CreateCollection(ctx, ana, CreateCollectionInput{Name: "Work stuff"})

	for _, ref := range []string{casa.ID, strings.ToUpper(casa.ID), "casa", "CASA", " Casa "} {
		c, err := s.ResolveCollection(ctx, ana, ref)
		mustOK(t, err)
		if c.ID != casa.ID {
			t.Errorf("ref %q resolved %s", ref, c.Name)
		}
	}
	c, err := s.ResolveCollection(ctx, ana, "work STUFF")
	mustOK(t, err)
	if c.ID != work.ID {
		t.Fatal("name lookup is case-insensitive")
	}
	_, err = s.ResolveCollection(ctx, ana, "nope")
	mustKind(t, err, NotFound)
	if !strings.Contains(err.Error(), "casa") {
		t.Fatalf("error should list accessible collections: %v", err)
	}

	// default without token: personal; with token default: Casa
	c, _ = s.ResolveCollection(ctx, ana, "")
	if !c.IsPersonal {
		t.Fatal("personal default")
	}
	// ambiguous names
	_, err = s.CreateCollection(ctx, ana, CreateCollectionInput{Name: "casa"})
	mustOK(t, err)
	_, err = s.ResolveCollection(ctx, ana, "casa ") // slug "casa" is exact, wins over names
	mustOK(t, err)
	_, err = s.ResolveCollection(ctx, ana, "CASA")
	mustOK(t, err) // slug match first
	_, err = s.pool.Exec(ctx, `UPDATE collections SET slug = 'other-slug' WHERE slug = 'casa-2'`)
	mustOK(t, err)
	_, err = s.pool.Exec(ctx, `UPDATE collections SET slug = 'first' WHERE slug = 'casa'`)
	mustOK(t, err)
	_, err = s.ResolveCollection(ctx, ana, "casa")
	mustKind(t, err, Validation)
}

func TestSlugify(t *testing.T) {
	tests := map[string]string{
		"Casa": "casa", "  Mi Casa  ": "mi-casa", "Ana's memory": "ana-s-memory", "Ñandú": "nandu", "!!!": "collection", "": "collection",
		strings.Repeat("a", 60): strings.Repeat("a", 40),
	}
	for in, want := range tests {
		if got := slugify(in); got != want {
			t.Errorf("slugify(%q) = %q, want %q", in, got, want)
		}
	}
}
