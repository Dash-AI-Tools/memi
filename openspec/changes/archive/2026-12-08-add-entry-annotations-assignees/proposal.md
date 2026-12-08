## Why

Agents and people working from the same household memory need to leave follow-ups on an entry ("paid, receipt attached", "called the dentist, moved to Friday") without rewriting its body, and to say who should act on it. Today an entry has one body and only the task type has a single person field, so agents overwrite each other's notes and cannot hand work to another agent.

## What Changes

- Entries gain **annotations**: short notes appended to an entry, any number of them, each attributed to the person and (for agents) the token that wrote it, with its time. People add them on the entry page; agents add them through a new MCP tool and a REST endpoint. The author or a collection owner can delete one; annotations are never edited.
- Every entry gains an optional **assignee set**: zero or more collection members and/or agents (API tokens of members). It is set on create and replaced on update through MCP, REST and the web form, shown on entry pages and feed rows, and filterable (`assignee`: a person, `agent:<name>`, `agent:me`, or `nobody`) in search, the feed and dashboard views.
- The built-in task type no longer has its own `assignee` person field in new collections; tasks use the entry's assignee set. Existing collections keep their task type unchanged (owners can remove the field themselves).
- Revoking a token removes it from every assignee set; removing a member from a collection removes that member and their tokens from the collection's assignee sets.
- `get_entry` (MCP) and `GET /api/v1/entries/{id}` return the entry's annotations and assignees; search results carry assignees and an annotation count.

## Capabilities

### New Capabilities
- `entry-annotations`: appending, listing and deleting attributed notes on an entry across MCP, REST and the web app.
- `entry-assignment`: assigning entries to members and agents, keeping assignee sets valid as tokens and memberships change, and filtering by assignee.

### Modified Capabilities

(none; the bootstrap capabilities have not been archived into `openspec/specs/` yet, so the surface changes are specified in the new capabilities.)

## Impact

- Database: migration `0002` adds `entry_annotations` and `entry_assignees`.
- `internal/core`: entries (assignees on create/update/read, annotation count), new annotations file, filter (`assignee`), token revoke and member removal clean-up, agent listing for pickers.
- `internal/mcpserver`: `annotate` and `delete_annotation` tools; `assignees` on `remember`/`update_entry`; `assignee` filter; richer `get_entry`.
- `internal/httpapi`: `POST /api/v1/entries/{id}/annotations`, `DELETE /api/v1/annotations/{id}`, `assignee` query parameter.
- `internal/web`: entry page (assignees, annotation list and form), entry form (assignee picker), feed rows and filter, dashboard view filter.
