package core

import (
	"strings"
	"testing"
)

func assigneeNames(e *Entry) string {
	var parts []string
	for _, a := range e.Assignees {
		parts = append(parts, a.Kind+":"+a.Name)
	}
	return strings.Join(parts, ",")
}

func TestAssignPeopleAndAgents(t *testing.T) {
	f := newFixture(t)
	claude := f.tokenActor(f.ana, "Claude on laptop", ScopeWrite)
	f.tokenActor(f.luis, "Cursor", ScopeWrite)

	e := f.add(f.ana, CreateEntryInput{Type: "task", Title: "Fix the sink",
		Assignees: []string{"Luis", "agent:Claude on laptop", "agent:cursor", "luis"}})
	if got := assigneeNames(e); got != "person:Luis,agent:Claude on laptop,agent:Cursor" {
		t.Fatalf("assignees %q", got)
	}
	for _, a := range e.Assignees {
		if a.Kind == AssigneeAgent && a.Name == "Claude on laptop" && (a.Owner != "Ana" || a.ID != claude.TokenID) {
			t.Fatalf("agent %+v", a)
		}
		if a.Kind == AssigneePerson && (a.Owner != "" || a.ID != f.luisUser.ID) {
			t.Fatalf("person %+v", a)
		}
	}

	// Update without assignees keeps them; agent:me replaces the set.
	title := "Fix the kitchen sink"
	e, err := f.s.UpdateEntry(f.ctx, claude, e.ID, UpdateEntryInput{Title: &title})
	mustOK(t, err)
	if len(e.Assignees) != 3 {
		t.Fatalf("kept %+v", e.Assignees)
	}
	me := []string{"agent:me"}
	e, err = f.s.UpdateEntry(f.ctx, claude, e.ID, UpdateEntryInput{Assignees: &me})
	mustOK(t, err)
	if got := assigneeNames(e); got != "agent:Claude on laptop" {
		t.Fatalf("agent:me %q", got)
	}
	none := []string{}
	e, err = f.s.UpdateEntry(f.ctx, f.ana, e.ID, UpdateEntryInput{Assignees: &none})
	mustOK(t, err)
	if len(e.Assignees) != 0 || e.Assignees == nil {
		t.Fatalf("cleared %+v", e.Assignees)
	}
}

func TestAssigneeValidation(t *testing.T) {
	f := newFixture(t)
	f.tokenActor(f.ana, "Claude", ScopeWrite)
	f.tokenActor(f.luis, "Claude", ScopeRead)
	_, err := f.s.CreateEntry(f.ctx, f.ana, f.casa.ID, CreateEntryInput{Type: "note", Title: "x", Assignees: []string{"agent:Gemini"}})
	if msg := fieldErr(t, err, "assignees"); !strings.Contains(msg, "Claude (Ana)") || !strings.Contains(msg, "Claude (Luis)") {
		t.Fatalf("unknown agent: %s", msg)
	}
	_, err = f.s.CreateEntry(f.ctx, f.ana, f.casa.ID, CreateEntryInput{Type: "note", Title: "x", Assignees: []string{"agent:claude"}})
	if msg := fieldErr(t, err, "assignees"); !strings.Contains(msg, "several") || !strings.Contains(msg, "owned by Luis") {
		t.Fatalf("ambiguous agent: %s", msg)
	}
	_, err = f.s.CreateEntry(f.ctx, f.ana, f.casa.ID, CreateEntryInput{Type: "note", Title: "x", Assignees: []string{"agent:me"}})
	if msg := fieldErr(t, err, "assignees"); !strings.Contains(msg, "API token") {
		t.Fatalf("agent:me from web: %s", msg)
	}
	_, err = f.s.CreateEntry(f.ctx, f.ana, f.casa.ID, CreateEntryInput{Type: "note", Title: "x", Assignees: []string{"Eve"}})
	fieldErr(t, err, "assignees")
	// An agent of a non-member is not assignable.
	f.tokenActor(f.eve, "Eve bot", ScopeWrite)
	_, err = f.s.CreateEntry(f.ctx, f.ana, f.casa.ID, CreateEntryInput{Type: "note", Title: "x", Assignees: []string{"agent:Eve bot"}})
	fieldErr(t, err, "assignees")
	var n int
	mustOK(t, f.s.pool.QueryRow(f.ctx, `SELECT count(*) FROM entries`).Scan(&n))
	if n != 0 {
		t.Fatal("failed creates must not store entries")
	}
	agents, err := f.s.ListAgents(f.ctx, f.luis, f.casa.ID)
	mustOK(t, err)
	if len(agents) != 2 || agents[0].OwnerName != "Ana" {
		t.Fatalf("agents %+v", agents)
	}
}

func TestAssigneesCleanedUp(t *testing.T) {
	f := newFixture(t)
	cursor := f.tokenActor(f.ana, "Cursor", ScopeWrite)
	luisBot := f.tokenActor(f.luis, "Luis bot", ScopeWrite)
	e := f.add(f.ana, CreateEntryInput{Type: "task", Title: "t", Assignees: []string{"me", "Luis", "agent:Cursor", "agent:Luis bot"}})
	other, err := f.s.CreateCollection(f.ctx, f.luis, CreateCollectionInput{Name: "Luis stuff"})
	mustOK(t, err)
	elsewhere, err := f.s.CreateEntry(f.ctx, f.luis, other.ID, CreateEntryInput{Type: "task", Title: "mine", Assignees: []string{"me", "agent:Luis bot"}})
	mustOK(t, err)

	mustOK(t, f.s.RevokeToken(f.ctx, f.ana, cursor.TokenID))
	got, err := f.s.GetEntry(f.ctx, f.ana, e.ID)
	mustOK(t, err)
	if names := assigneeNames(got); names != "person:Ana,person:Luis,agent:Luis bot" {
		t.Fatalf("after revoke %q", names)
	}

	mustOK(t, f.s.LeaveCollection(f.ctx, f.luis, f.casa.ID))
	got, err = f.s.GetEntry(f.ctx, f.ana, e.ID)
	mustOK(t, err)
	if names := assigneeNames(got); names != "person:Ana" {
		t.Fatalf("after leave %q", names)
	}
	still, err := f.s.GetEntry(f.ctx, f.luis, elsewhere.ID)
	mustOK(t, err)
	if len(still.Assignees) != 2 || still.Assignees[1].ID != luisBot.TokenID {
		t.Fatalf("other collection must keep assignees: %+v", still.Assignees)
	}
}

func TestFilterByAssignee(t *testing.T) {
	f := newFixture(t)
	bot := f.tokenActor(f.ana, "Bot", ScopeWrite)
	f.add(f.ana, CreateEntryInput{Type: "task", Title: "mine", Assignees: []string{"me"}})
	f.add(f.ana, CreateEntryInput{Type: "task", Title: "luis", Assignees: []string{"Luis"}})
	f.add(f.ana, CreateEntryInput{Type: "task", Title: "bot", Assignees: []string{"agent:Bot", "me"}})
	f.add(f.ana, CreateEntryInput{Type: "task", Title: "nobody"})
	titles := func(actor Actor, assignee string) string {
		t.Helper()
		res, err := f.s.Search(f.ctx, actor, Filter{Collection: f.casa.ID, Assignee: assignee, Sort: SortCreatedDesc})
		mustOK(t, err)
		var out []string
		for _, e := range res.Entries {
			out = append(out, e.Title)
		}
		return strings.Join(out, ",")
	}
	cases := map[string]string{"me": "bot,mine", "Luis": "luis", "agent:Bot": "bot", "nobody": "nobody", "NOBODY": "nobody"}
	for ref, want := range cases {
		if got := titles(f.ana, ref); got != want {
			t.Errorf("assignee %q: got %q want %q", ref, got, want)
		}
	}
	if got := titles(bot, "agent:me"); got != "bot" {
		t.Errorf("agent:me: %q", got)
	}
	_, err := f.s.Search(f.ctx, f.ana, Filter{Collection: f.casa.ID, Assignee: "agent:nope"})
	fieldErr(t, err, "assignee")
}
