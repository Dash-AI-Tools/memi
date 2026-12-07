# Spec Delta

## Purpose
Give any MCP-capable AI agent an authenticated, self-describing toolset to write to and query the collective memory on behalf of the person who owns its token.

## ADDED Requirements

### Requirement: MCP endpoint and authentication
The system SHALL expose an MCP server over the stateless Streamable HTTP transport at path `/mcp`, with no server-side session between requests. Every request SHALL require `Authorization: Bearer <api token>`; requests without a valid token SHALL receive HTTP 401 with a `WWW-Authenticate: Bearer` header. All tool calls SHALL execute as the token's owner with the token's scope, under the same permission rules as the web app.

#### Scenario: Connect with token
- **WHEN** an MCP client initializes at `/mcp` with a valid token
- **THEN** the initialization succeeds and `tools/list` returns the Memi tools

#### Scenario: Missing token
- **WHEN** an MCP client connects without an Authorization header
- **THEN** it receives HTTP 401

### Requirement: Self-describing server
The server SHALL provide instructions explaining what Memi is, that the agent should call `whoami` and `list_types` before writing, and how to choose a type. Every tool SHALL have a description and a JSON input schema with described parameters. Tool results SHALL be returned as structured content plus a concise text rendering.

#### Scenario: Agent discovers types before writing
- **WHEN** an agent calls `list_types` for "Casa"
- **THEN** it receives each type's key, name, description, date field and field definitions (key, label, kind, required, options)

### Requirement: Identity and discovery tools
The server SHALL provide tools for the agent to learn who it acts for and what it can use; optional `collection` parameters follow default collection resolution:
- `whoami`: caller's name, email, token name, scope, default collection, and collections with role.
- `list_collections`: collections the caller belongs to with role, member names, timezone, currency.
- `list_types {collection?}`: entry types with field definitions.

#### Scenario: Agent learns its identity
- **WHEN** an agent calls `whoami`
- **THEN** it receives the owner's name and email, the token name and scope, the default collection and every usable collection with its role

#### Scenario: Agent lists collections
- **WHEN** an agent calls `list_collections`
- **THEN** it receives each collection with the caller's role, member names, timezone and currency

### Requirement: Type definition tool
The server SHALL provide `save_type {collection?, key, name, description?, icon?, color?, date_field?, fields[]}` to create a type, or replace an existing type's definition when the key exists (write scope, editor role). Optional `collection` parameters follow default collection resolution.

#### Scenario: Replace a type definition
- **WHEN** an editor's write-scope token calls `save_type` with the key of an existing type
- **THEN** the definition is replaced and existing entries are kept

### Requirement: Remember tool
The server SHALL provide `remember {collection?, type, title?, body?, data?, tags?, date?}` to create an entry; `date` sets the type's date field when it has one, and the created entry is returned. Optional `collection` parameters follow default collection resolution.

#### Scenario: Remember an expense
- **WHEN** an agent calls `remember` with type "expense", title "Pharmacy", data {amount: 23.1, category: "health", paid_by: "me"}
- **THEN** the entry is created in the default collection attributed to the token owner and token name, and the result contains its id

### Requirement: Entry change tools
The server SHALL provide these tools for changing existing entries:
- `update_entry {id, type?, title?, body?, data?, tags?, date?}`: partial update; `data` keys merge into existing data and a null value clears a field.
- `delete_entry {id}`.
- `attach_file {entry_id, filename, content_base64, content_type?}`.

#### Scenario: Partial update of an entry
- **WHEN** an agent calls `update_entry` with an id and data {done: true}
- **THEN** only that data key changes and the updated entry is returned

### Requirement: Search and read tools
The server SHALL provide `search {collection?, query?, types?, tags?, author?, range?, from?, to?, where?, sort?, limit?, offset?}`, which uses the shared filter model and returns entries (id, type, title, body excerpt up to 500 chars, data, tags, date, author, token name, attachment count) and total. It SHALL also provide `get_entry {id}`, which returns one entry with full body, data, tags, attribution and attachment metadata with download URLs.

#### Scenario: Search returns excerpts
- **WHEN** an agent calls `search` and a matching entry has a body longer than 500 characters
- **THEN** the result contains the first 500 characters of that body, and `get_entry` returns the full body

### Requirement: Aggregate tool
The server SHALL provide `aggregate {collection?, op, field?, group_by?, ...filter}`, which computes an aggregation with the shared filter model.

#### Scenario: Ask how much was spent
- **WHEN** an agent calls `aggregate` with op "sum", field "amount", types ["expense"], range "this_month", group_by "category"
- **THEN** it receives the per-category sums and total in the collection currency

### Requirement: Dashboard tools
The server SHALL provide these dashboard tools:
- `list_dashboards {collection?}`.
- `get_dashboard {id, range?, from?, to?, author?, tags?, query?}`: dashboard with each view's computed results.
- `save_dashboard {collection?, id?, name, description?, views[]}`: create a dashboard, or replace one by id (write scope, editor role).

#### Scenario: Read a dashboard with an override
- **WHEN** an agent calls `get_dashboard` with range "this_week"
- **THEN** each view's result is computed with that range applied on top of its saved filter

#### Scenario: Replace a dashboard
- **WHEN** an editor's write-scope token calls `save_dashboard` with an existing id and a new list of views
- **THEN** the dashboard's name, description and all views are replaced

### Requirement: Actionable tool errors
Validation, permission and not-found failures SHALL be returned as tool results with `isError: true` and a message that tells the agent how to correct the call (for example the list of valid type keys, valid select options, or the missing required fields), rather than as protocol errors.

#### Scenario: Unknown type
- **WHEN** an agent calls `remember` with type "expenses"
- **THEN** the tool result is an error listing the valid type keys of that collection

#### Scenario: Read-only token writes
- **WHEN** an agent with a read-scoped token calls `remember`
- **THEN** the tool result is an error stating the token is read-only
