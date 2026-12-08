package core

import (
	"context"
	"fmt"
	"strings"
)

const maxAssignees = 20

// Assignee kinds.
const (
	AssigneePerson = "person"
	AssigneeAgent  = "agent"
)

// agentPrefix marks an assignee reference as an agent (API token).
const agentPrefix = "agent:"

// Assignee is someone an entry is assigned to: a collection member (person)
// or an API token of a member (agent).
type Assignee struct {
	Kind  string `json:"kind"`            // person or agent
	ID    string `json:"id"`              // user id or token id
	Name  string `json:"name"`            // person or token name
	Owner string `json:"owner,omitempty"` // agents: the token owner's name
}

// Ref is the reference that selects this assignee again in an input or filter.
func (a Assignee) Ref() string {
	if a.Kind == AssigneeAgent {
		return agentPrefix + a.ID
	}
	return a.ID
}

// Agent is an active API token of a collection member; agents can be assigned entries.
type Agent struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	OwnerID   string `json:"owner_id"`
	OwnerName string `json:"owner_name"`
}

// ListAgents returns the active tokens of the collection's members (any member).
func (s *Service) ListAgents(ctx context.Context, actor Actor, collectionID string) ([]Agent, error) {
	col, err := s.Authorize(ctx, actor, collectionID, RoleViewer)
	if err != nil {
		return nil, err
	}
	ev := &env{s: s, actor: actor, col: col}
	return ev.agents(ctx)
}

func (e *env) agents(ctx context.Context) ([]Agent, error) {
	if e.agentsLoaded {
		return e.agentList, nil
	}
	rows, err := e.s.pool.Query(ctx, `
		SELECT t.id, t.name, u.id, u.name
		FROM api_tokens t
		JOIN collection_members m ON m.user_id = t.user_id AND m.collection_id = $1
		JOIN users u ON u.id = t.user_id
		WHERE t.revoked_at IS NULL ORDER BY u.name, t.name, t.id`, e.col.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Agent{}
	for rows.Next() {
		var a Agent
		if err := rows.Scan(&a.ID, &a.Name, &a.OwnerID, &a.OwnerName); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	e.agentList, e.agentsLoaded = out, true
	return out, nil
}

func agentLabels(as []Agent, withID bool) string {
	parts := make([]string, len(as))
	for i, a := range as {
		if withID {
			parts[i] = fmt.Sprintf("%s%s (%s, owned by %s)", agentPrefix, a.ID, a.Name, a.OwnerName)
		} else {
			parts[i] = fmt.Sprintf("%s (%s)", a.Name, a.OwnerName)
		}
	}
	return strings.Join(parts, ", ")
}

// resolveAgent maps an agent reference (token name, token id or "me" for the
// calling token) to an active token of a member. With anyUUID a well-formed id
// is accepted as is (to filter by an agent that is no longer active).
func (e *env) resolveAgent(ctx context.Context, ref string, anyUUID bool) (string, string) {
	ref = strings.TrimSpace(ref)
	if strings.EqualFold(ref, "me") {
		if e.actor.TokenID == "" {
			return "", "agent:me only works when an agent calls with its API token; name the agent instead"
		}
		return e.actor.TokenID, ""
	}
	as, err := e.agents(ctx)
	if err != nil {
		return "", err.Error()
	}
	if ValidUUID(ref) {
		for _, a := range as {
			if strings.EqualFold(a.ID, ref) {
				return a.ID, ""
			}
		}
		if anyUUID {
			return strings.ToLower(ref), ""
		}
	}
	var hits []Agent
	for _, a := range as {
		if strings.EqualFold(a.Name, ref) {
			hits = append(hits, a)
		}
	}
	switch {
	case len(hits) == 1:
		return hits[0].ID, ""
	case len(hits) > 1:
		return "", fmt.Sprintf("agent %q matches several API tokens; use one of: %s", ref, agentLabels(hits, true))
	case len(as) == 0:
		return "", fmt.Sprintf("no agent matches %q: no member of this collection has an active API token", ref)
	}
	return "", fmt.Sprintf("no agent matches %q; agents in this collection: %s", ref, agentLabels(as, false))
}

// assigneeRef is a resolved assignee: exactly one of the ids is set.
type assigneeRef struct{ userID, tokenID string }

// resolveAssignees validates assignee references: "me", an email, a name or a
// user id for people; "agent:" plus a token name or id, or "agent:me", for agents.
func (e *env) resolveAssignees(ctx context.Context, refs []string) ([]assigneeRef, error) {
	out := []assigneeRef{}
	seen := map[assigneeRef]bool{}
	for _, raw := range refs {
		ref := strings.TrimSpace(raw)
		if ref == "" {
			continue
		}
		var r assigneeRef
		var msg string
		if len(ref) >= len(agentPrefix) && strings.EqualFold(ref[:len(agentPrefix)], agentPrefix) {
			r.tokenID, msg = e.resolveAgent(ctx, ref[len(agentPrefix):], false)
		} else {
			r.userID, msg = e.resolveMember(ctx, ref, false)
		}
		if msg != "" {
			return nil, NewValidation("invalid assignees: "+msg, map[string]string{"assignees": msg})
		}
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	if len(out) > maxAssignees {
		msg := fmt.Sprintf("at most %d assignees per entry (got %d)", maxAssignees, len(out))
		return nil, NewValidation("invalid assignees: "+msg, map[string]string{"assignees": msg})
	}
	return out, nil
}

// setAssignees replaces an entry's assignee set, keeping the assignment time
// of assignees that stay.
func setAssignees(ctx context.Context, q querier, entryID string, refs []assigneeRef) error {
	users, tokens := []string{}, []string{}
	for _, r := range refs {
		if r.userID != "" {
			users = append(users, r.userID)
		} else {
			tokens = append(tokens, r.tokenID)
		}
	}
	if _, err := q.Exec(ctx, `
		DELETE FROM entry_assignees WHERE entry_id = $1
		AND NOT (coalesce(user_id = ANY($2::uuid[]), false) OR coalesce(token_id = ANY($3::uuid[]), false))`,
		entryID, users, tokens); err != nil {
		return err
	}
	for _, r := range refs {
		if _, err := q.Exec(ctx, `INSERT INTO entry_assignees (entry_id, user_id, token_id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
			entryID, nullIfEmpty(r.userID), nullIfEmpty(r.tokenID)); err != nil {
			return err
		}
	}
	return nil
}

// fillAssignees loads the assignee sets of a page of entries in one query.
func fillAssignees(ctx context.Context, q querier, entries []Entry) error {
	if len(entries) == 0 {
		return nil
	}
	ids := make([]string, len(entries))
	at := make(map[string]int, len(entries))
	for i := range entries {
		ids[i] = entries[i].ID
		at[entries[i].ID] = i
		entries[i].Assignees = []Assignee{}
	}
	rows, err := q.Query(ctx, `
		SELECT a.entry_id::text, a.user_id IS NULL, coalesce(a.user_id, a.token_id)::text,
			coalesce(pu.name, t.name, ''), coalesce(ou.name, '')
		FROM entry_assignees a
		LEFT JOIN users pu ON pu.id = a.user_id
		LEFT JOIN api_tokens t ON t.id = a.token_id
		LEFT JOIN users ou ON ou.id = t.user_id
		WHERE a.entry_id = ANY($1::uuid[])
		ORDER BY a.user_id IS NULL, lower(coalesce(pu.name, t.name, '')), a.assigned_at`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var eid string
		var agent bool
		var a Assignee
		if err := rows.Scan(&eid, &agent, &a.ID, &a.Name, &a.Owner); err != nil {
			return err
		}
		a.Kind = AssigneePerson
		if agent {
			a.Kind = AssigneeAgent
		} else {
			a.Owner = ""
		}
		i := at[eid]
		entries[i].Assignees = append(entries[i].Assignees, a)
	}
	return rows.Err()
}

// assigneeCond compiles the assignee filter: a person, an agent ("agent:..."),
// or "nobody" for unassigned entries.
func (p *plan) assigneeCond(ctx context.Context, ref string) (string, error) {
	if strings.EqualFold(ref, "nobody") {
		return "NOT EXISTS (SELECT 1 FROM entry_assignees x WHERE x.entry_id = e.id)", nil
	}
	if len(ref) >= len(agentPrefix) && strings.EqualFold(ref[:len(agentPrefix)], agentPrefix) {
		id, msg := p.ev.resolveAgent(ctx, ref[len(agentPrefix):], true)
		if msg != "" {
			return "", invalid("assignee", "%s", msg)
		}
		return "EXISTS (SELECT 1 FROM entry_assignees x WHERE x.entry_id = e.id AND x.token_id = " + p.b.add(id) + "::uuid)", nil
	}
	id, msg := p.ev.resolveMember(ctx, ref, true)
	if msg != "" {
		return "", invalid("assignee", "%s", msg)
	}
	return "EXISTS (SELECT 1 FROM entry_assignees x WHERE x.entry_id = e.id AND x.user_id = " + p.b.add(id) + "::uuid)", nil
}
