## Context

Entries live in `entries` with one `body`; attribution is `created_by` (user) plus `token_id`/`created_via` (agent). Agents are API tokens; a token always acts for one user. Person references already resolve through `env.resolveMember` ("me", email, name, id). The filter model (`core.Filter`) is shared by search, aggregate and dashboard views.

## Goals / Non-Goals

**Goals:** many attributed notes per entry from agents and people; assign an entry to any mix of members and agents; filter by assignee everywhere the filter model is used.

**Non-Goals:** editing annotations, notifications, threaded replies, annotations in full-text search, assignee grouping in aggregates, per-type opt-in.

## Decisions

### D1. Two tables, not JSON on `entries`
`entry_annotations(id, entry_id, collection_id, body, created_by, token_id, created_via, created_at)` mirrors entry attribution, cascades with the entry, and keeps `entries.updated_at` meaning "the entry changed". `entry_assignees(entry_id, user_id, token_id, assigned_at)` with a CHECK that exactly one of `user_id`/`token_id` is set and partial unique indexes per kind. Relational rows make the assignee filter an indexed `EXISTS` and let token revocation and member removal clean up with one `DELETE`. Alternative (a `jsonb` array on entries) was rejected: clean-up would need rewriting entry rows and the filter would need a GIN expression per kind.

### D2. Agent = API token
An agent assignee references `api_tokens.id`. Candidates are non-revoked tokens of current members. Tokens are named by their owners, so names can repeat; an ambiguous name fails with the candidates listed as "name (owner)" and their ids. `agent:me` maps to the calling token and is refused for web sessions.

### D3. String references, one field
`assignees: []string` keeps MCP and REST inputs flat: person refs reuse `resolveMember`; the `agent:` prefix selects tokens. Output is structured: `{kind, id, name, owner}`. The web form posts user ids and `agent:<token id>`, which go through the same resolver.

### D4. Clean-up at the source
`RevokeToken` deletes the token's assignee rows in the same statement batch; `removeMember` deletes the member's and their tokens' rows for that collection inside its existing transaction. Reads therefore never need to filter stale assignees. Token rows are never hard-deleted, so `ON DELETE CASCADE` only matters for user deletion.

### D5. Permissions
Annotating and assigning are writes: write-scope token and editor role. Deleting an annotation additionally needs authorship (`created_by` = actor user) or the owner role. Annotation limits: 10,000 characters, 200 per entry (checked under a row lock on the entry, like attachments).

### D6. Loading
`collectEntries` gains an annotation count subquery and a batched assignee query (one query per page, like `fillPeople`). Annotations themselves load only on single-entry reads.

### D7. One way to assign
The seeded task type drops its `assignee` person field so the task form does not show two assignee controls. Only new collections get the new seed; existing task types and the values stored in `data.assignee` are left alone, because rewriting user-owned type definitions and entry data in a migration is not reversible.

## Risks / Trade-offs

- [Token names are not unique] → ambiguity error lists ids; the web picker uses ids.
- [Assignee filter on a former member] → `resolveMember(..., anyUUID=true)` as for `author`; it matches nothing after clean-up, which is correct.
- [Extra query per entry page] → one batched query per page; pages are capped at 200.

## Migration Plan

Additive migration `0002_annotations_assignees.sql`; no backfill. Rollback is dropping the two tables.
