# MCP reference

Memi exposes its memory to AI agents through the Model Context Protocol. This page documents the endpoint, the 17 tools, the filter model they share, and how errors work.

## Endpoint and authentication

- URL: `<MEMI_BASE_URL>/mcp` (for example `http://localhost:8080/mcp`)
- Transport: Streamable HTTP, stateless: there is no server-side session, so every request is authenticated on its own and a server restart or a proxy in front loses nothing.
- Auth: `Authorization: Bearer memi_...` on every request. Without a valid token the server answers HTTP 401 with `WWW-Authenticate: Bearer` (a missing header gets a plain-text message that shows the expected header).

Create tokens in the web app (Tokens page). A token acts as its owner: tool calls follow the same roles as the web app (owner, editor, viewer) and the token's scope. A `read` token can use every tool except those that write (`create_collection`, `save_type`, `remember`, `update_entry`, `delete_entry`, `attach_file`, `annotate`, `delete_annotation`, `save_dashboard`); those return an error saying the token has read-only scope. Non-members of a collection get "not found", never "forbidden".

Client setup snippets are in the [README](../README.md#connect-your-agent).

## Server instructions

On connection the server sends instructions that tell the agent, in short:

- what Memi is: a shared memory of typed entries in personal or shared collections that people and agents read and write together;
- to call `whoami` first (identity, token scope, default collection, roles) and `list_types` before writing, and to pick the most specific type;
- to create a collection with `create_collection` when none fits, then add types with `save_type`, passing the new slug explicitly;
- to attach photos, receipts and documents with `attach_file`;
- how to write: put the type's attributes in `data` using the keys from `list_types`, use `tags` for free-form topics, give money as plain numbers in the collection currency, send dates as `YYYY-MM-DD` or RFC 3339, and search before creating to avoid duplicates;
- to use `search` for finding entries and `aggregate` for totals, counts and breakdowns, and to read tool errors and retry with corrected arguments.

Every tool has a description and a JSON input schema with described parameters. Results come back as structured content plus a short text rendering. Entry dates in results are RFC 3339 in UTC.

## Conventions

- Collections: every tool that takes `collection` accepts an id, a slug, or a case-insensitive exact name among collections you belong to. If omitted, the token's default collection is used, otherwise your personal collection.
- Ids are UUIDs.
- Dates: `YYYY-MM-DD`, or RFC 3339 datetimes (`2026-03-03T09:00:00+01:00`). A datetime without an offset is read in the collection's timezone.
- Numbers: numeric strings such as `"42.50"` are accepted for number and money fields and stored as numbers.
- Person fields and `author`: accept `"me"`, a member's email, a member's display name or a user id (case-insensitive, must be unambiguous).
- Select fields: values must match one of the field's options (case-insensitive matching is applied to the option list; errors list the allowed options).

## Tools

### whoami

Who the token belongs to and what it can reach. No parameters.

Result: `name`, `email`, `token_name`, `scope` (`read` or `write`), `default_collection` (a slug) and `collections`, the collections you belong to with your role. Each collection has `id`, `slug`, `name`, `description`, `role`, `timezone`, `currency` and `personal`.

```json
{
  "name": "Luis", "email": "luis@example.com",
  "token_name": "Grok on phone", "scope": "write",
  "default_collection": "casa",
  "collections": [
    {"id": "0c7e...", "slug": "casa", "name": "Casa", "role": "editor",
     "timezone": "Europe/Madrid", "currency": "EUR", "personal": false},
    {"id": "9a41...", "slug": "luis-s-memory", "name": "Luis's memory", "role": "owner",
     "timezone": "Europe/Madrid", "currency": "EUR", "personal": true}]
}
```

### list_collections

Collections you belong to, with role, timezone and currency, a `members` list (`name`, `role`) and an `agents` list (`name`, `owner`, `ref`: members' active API tokens, which entries can be assigned to) for each. No parameters. Result: `{"collections": [...]}` with the same collection fields as `whoami`.

### create_collection

Create a shared collection. Needs a `write` token. You (the token's owner) become its owner and only member; invite people from the web app. The collection gets the default types below and an Overview dashboard, exactly like one created in the web app. Your default collection does not change, so pass the returned `slug` as `collection` to other tools. Create one only when none of your collections fits; then use `save_type` to add its types.

| Parameter | Type | Required | Notes |
| --- | --- | --- | --- |
| `name` | string | yes | Up to 100 characters. The slug is derived from it (`family-trip`, then `family-trip-2`, ...). |
| `description` | string | no | Up to 1000 characters. |
| `timezone` | string | no | IANA name such as `Europe/Madrid`; defaults to `MEMI_DEFAULT_TIMEZONE`. |
| `currency` | string | no | ISO 4217 code such as `EUR`; defaults to `MEMI_DEFAULT_CURRENCY`. |

Result: the collection (`id`, `slug`, `name`, `description`, `role` = `owner`, `timezone`, `currency`, `personal` = false). Invalid fields return a validation error naming each one.

### list_types

| Parameter | Type | Required | Notes |
| --- | --- | --- | --- |
| `collection` | string | no | Default resolution applies. |

Returns `collection` (the slug), `currency` and `types`. Each type has `key`, `name`, `description`, `icon`, `color`, `date_field`, `entry_count` and `fields` (each with `key`, `label`, `kind`, `required`, `options`, `currency`). Call this before writing so you know the valid keys and fields.

Field kinds: `text`, `longtext`, `number`, `money`, `date`, `datetime`, `boolean`, `select`, `multiselect`, `person`, `url`.

Default types in every new collection:

| Key | Fields | Primary date field |
| --- | --- | --- |
| `note` | none | creation time |
| `event` | `starts_at` datetime (required), `ends_at` datetime, `location` text | `starts_at` |
| `reminder` | `remind_at` datetime (required), `done` boolean | `remind_at` |
| `task` | `due` date, `done` boolean, `assignee` person | `due` |
| `goal` | `target_date` date, `progress` number, `status` select: `active`, `achieved`, `dropped` | `target_date` |
| `expense` | `amount` money (required), `category` select: `groceries`, `housing`, `utilities`, `transport`, `health`, `dining`, `entertainment`, `shopping`, `travel`, `other`; `paid_by` person, `spent_on` date | `spent_on` |
| `debt` | `amount` money (required), `owed_by` text, `owed_to` text, `due` date, `settled` boolean | `due` |

Collections can edit these and add their own, so always check `list_types`.

### save_type

Create a type, or replace its definition when the key already exists. Needs a `write` token and the editor role.

| Parameter | Type | Required | Notes |
| --- | --- | --- | --- |
| `collection` | string | no | |
| `key` | string | yes | Lowercase letters, digits, underscore; 1 to 32 characters; starts with a letter. |
| `name` | string | yes | Display name. |
| `description` | string | no | Guidance for agents on when to use the type. |
| `icon` | string | no | An emoji. |
| `color` | string | no | A color such as `#2563eb`. |
| `date_field` | string | no | Key of a `date` or `datetime` field used as the entry's primary date. |
| `fields` | array | yes | Field definitions: `key`, `label`, `kind`, `required` (bool), `options` (select/multiselect), `currency` (money, overrides the collection currency). |

Replacing a definition does not rewrite existing entries. Values of removed fields are kept but ignored. Result: the saved type, in the same shape as an item of `list_types`.

```json
{"key": "pet_vet", "name": "Vet visit", "date_field": "visit_at",
 "fields": [{"key": "pet", "label": "Pet", "kind": "text", "required": true},
            {"key": "cost", "label": "Cost", "kind": "money"},
            {"key": "visit_at", "label": "Visit", "kind": "datetime"}]}
```

### remember

Create an entry. Needs a `write` token and the editor role.

| Parameter | Type | Required | Notes |
| --- | --- | --- | --- |
| `collection` | string | no | |
| `type` | string | yes | A type key from `list_types`. |
| `title` | string | one of title/body | Up to 300 characters. |
| `body` | string | one of title/body | Free text, up to 100,000 characters. |
| `data` | object | depends on type | Field values by field key. Required fields must be present; unknown keys are rejected. |
| `tags` | string[] | no | Lowercased and trimmed; at most 32 tags of up to 64 characters. |
| `date` | string | no | Sets the type's date field when it has one (so `date` on an `expense` sets `spent_on`); for types without a date field it sets the primary date directly. |
| `assignees` | string[] | no | People and agents to assign: `"me"`, a member name, email or user id, or `"agent:"` plus a token name or id (`"agent:me"` is the calling token). At most 20. `list_collections` lists each collection's agents. |

At least one of `title` or `body` is required. When no date is given, the primary date is the time of creation.

Example call:

```json
{"type": "expense", "title": "Supermarket", "data": {"amount": 82.4, "category": "groceries", "paid_by": "me"},
 "tags": ["weekly"], "date": "2026-12-05"}
```

Result: the created entry with its full body:

```json
{"id": "5b0c...", "collection_id": "0c7e...", "type": "expense", "title": "Supermarket", "body": "",
 "data": {"amount": 82.4, "category": "groceries", "paid_by": "5f2d...", "spent_on": "2026-12-05"},
 "tags": ["weekly"], "date": "2026-12-05T00:00:00Z", "author": "Luis", "token_name": "Grok on phone",
 "created_at": "2026-12-07T10:12:03Z", "updated_at": "2026-12-07T10:12:03Z", "attachment_count": 0}
```

`date` is the primary date (UTC), `author` the member's name and `token_name` the token that created it (`web` for entries made in the web app). Person fields are stored as user ids.

### search

Search entries with the shared filter model (see below).

| Parameter | Type | Notes |
| --- | --- | --- |
| `collection` | string | |
| `query` | string | Full-text query. |
| `types` | string[] | Type keys; entries of any listed type. |
| `tags` | string[] | Entries having all listed tags. |
| `author` | string | `"me"`, email, display name, or user id. |
| `assignee` | string | A person (`"me"`, name, email, user id), an agent (`"agent:<token name or id>"`, `"agent:me"`), or `"nobody"` for unassigned entries. |
| `range` | string | A relative range. |
| `from`, `to` | string | Absolute bounds, inclusive. |
| `where` | object[] | Field conditions `{field, op, value}`. |
| `sort` | string | `date_desc` (default), `date_asc`, `created_desc`, `updated_desc`, `relevance`. |
| `limit` | integer | Default 20, maximum 200. |
| `offset` | integer | Default 0. |

Result: `total` (the number of matches, regardless of `limit`), `count` (entries in this page), `offset` and `entries`. Each entry has `id`, `collection_id`, `type`, `title`, `body` (an excerpt of up to 500 characters), `data`, `tags`, `date`, `author`, `token_name`, `created_at`, `updated_at`, `attachment_count`, `assignees` and `annotation_count`; use `get_entry` for the full body, the attachments and the notes.

Example, not-done reminders in the next week:

```json
{"types": ["reminder"], "range": "next_7d", "where": [{"field": "done", "op": "neq", "value": true}], "sort": "date_asc"}
```

### get_entry

| Parameter | Type | Required |
| --- | --- | --- |
| `id` | string | yes |

Returns one entry in the same shape as a `remember` result (full body, data, tags, `author`, `token_name`) plus `attachments`, each with `id`, `filename`, `content_type`, `size_bytes` and a download `url`, and `annotations` (notes, oldest first), each with `id`, `text`, `author`, `token_name` and `created_at`. Download URLs need the same bearer token.

Every entry result carries `assignees`, each with `kind` (`person` or `agent`), `name`, `owner` (agents: the member who owns the token) and `ref` (pass it back in `assignees` or the `assignee` filter).

### update_entry

Partial update. Needs a `write` token and the editor role.

| Parameter | Type | Required | Notes |
| --- | --- | --- | --- |
| `id` | string | yes | |
| `type` | string | no | Move to another type of the same collection (data is re-validated). |
| `title` | string | no | |
| `body` | string | no | |
| `data` | object | no | Keys are merged into the existing data. A `null` value clears that field. |
| `tags` | string[] | no | Replaces the tags. |
| `date` | string | no | Same meaning as in `remember`. |
| `assignees` | string[] | no | Replaces the assignee set (same references as in `remember`); `[]` unassigns everyone. Omit to keep it. |

```json
{"id": "5b0c...", "data": {"done": true}}
```

Only the supplied properties change; `updated_at` changes too. Result: the updated entry.

### delete_entry

| Parameter | Type | Required |
| --- | --- | --- |
| `id` | string | yes |

Permanently deletes the entry and its attachments. Needs a `write` token and the editor role. Result: `{"deleted": true, "id": "..."}`.

### attach_file

Attach a file to an entry. Needs a `write` token and the editor role.

| Parameter | Type | Required | Notes |
| --- | --- | --- | --- |
| `entry_id` | string | yes | |
| `filename` | string | yes | |
| `content_base64` | string | yes | Base64 of the file, with no `data:` prefix needed (a `data:` URL prefix, line breaks, URL-safe alphabet and missing padding are tolerated). Invalid base64 is a validation error. |
| `content_type` | string | no | MIME type; detected from the content when omitted. |

Images are stored wherever the server keeps attachments: in PostgreSQL, or in a private SeaweedFS bucket when the operator enabled it. Either way the result and `get_entry` show the same Memi download `url`, never a storage address. With SeaweedFS enabled, an image upload during a storage outage fails with "file storage is temporarily unavailable; try again in a few minutes" and attaches nothing; retry later.

Result: the attachment (`id`, `filename`, `content_type`, `size_bytes`, `url`). Limits: each file up to `MEMI_MAX_UPLOAD_MB` (default 10 MB), at most 20 attachments per entry. Base64 inflates the payload by a third, so large files are better sent through the [REST API](api.md#post-apiv1entriesidattachments).

### annotate

Append a note to an entry without changing the entry. Needs a `write` token and the editor role. An entry can hold up to 200 notes from any mix of people and agents; notes cannot be edited.

| Parameter | Type | Required | Notes |
| --- | --- | --- | --- |
| `entry_id` | string | yes | |
| `text` | string | yes | Plain text, 1 to 10,000 characters. |

Result: the note (`id`, `text`, `author`, `token_name`, `created_at`).

### delete_annotation

| Parameter | Type | Required |
| --- | --- | --- |
| `id` | string | yes |

Deletes one note. Only the note's author (through any of their tokens or the web app) or an owner of the collection may; others get a forbidden error. Result: `{"deleted": true, "id": "..."}`.

### aggregate

Compute a number over the entries matching a filter.

| Parameter | Type | Notes |
| --- | --- | --- |
| `op` | string | Required: `count`, `sum`, `avg`, `min`, `max`. |
| `field` | string | Required for `sum`, `avg`, `min`, `max`. Must be a `number` or `money` field. |
| `group_by` | string | Optional; see the aggregation section. |
| `collection`, `query`, `types`, `tags`, `author`, `range`, `from`, `to`, `where` | | The filter model, same as `search`. `sort`, `limit` and `offset` are ignored. |

Result:

```json
{"collection": "casa", "op": "sum", "field": "amount", "group_by": "category", "total": 163.9, "count": 4,
 "currency": "EUR",
 "groups": [{"key": "groceries", "label": "groceries", "value": 140.8, "count": 3},
            {"key": "health", "label": "health", "value": 23.1, "count": 1}]}
```

`total` is the overall value across all matching entries; `count` is how many entries contributed. `field`, `group_by` and `currency` are omitted when they do not apply; `groups` is empty without `group_by`.

### list_dashboards

| Parameter | Type | Required |
| --- | --- | --- |
| `collection` | string | no |

Result: `collection` and `dashboards`, each with `id`, `name`, `description` and `views` (the titles of its panels). Use `get_dashboard` for computed results.

### get_dashboard

Returns a dashboard with every view's computed results.

| Parameter | Type | Required | Notes |
| --- | --- | --- | --- |
| `id` | string | yes | |
| `range` | string | no | Dashboard-wide relative range. Replaces the date range of every view, including views that have none. |
| `from`, `to` | string | no | Dashboard-wide absolute range (`YYYY-MM-DD`). Replaces view ranges like `range`. |
| `author` | string | no | Replaces each view's author. |
| `tags` | string[] | no | Added to each view's tags: entries must have all of them. |
| `query` | string | no | Text query every view must also match, in addition to its own. |

Result: `id`, `name`, `description` and `views`. Each view result has `title`, `kind` and then, by kind: `total`, `entries` (and `columns` for `table`) for `list` and `table`; `op`, `field`, `value`, `count` and `currency` for `metric`; the same plus `groups` (`key`, `label`, `value`, `count`) for `breakdown`, where `value` is the overall total. A view whose configuration no longer validates reports an `error` string instead of failing the whole dashboard.

```json
{"id": "c3d1...", "name": "Overview", "views": [
  {"title": "Spent this month", "kind": "metric", "total": 0, "op": "sum", "field": "amount",
   "value": 163.9, "count": 4, "currency": "EUR"}]}
```

### save_dashboard

Create a dashboard, or replace one when `id` is given. Needs a `write` token and the editor role.

| Parameter | Type | Required | Notes |
| --- | --- | --- | --- |
| `collection` | string | no | |
| `id` | string | no | Replace this dashboard (all its views). |
| `name` | string | yes | |
| `description` | string | no | |
| `views` | array | yes | Up to 24 views, see below. |

A view has:

| Property | Notes |
| --- | --- |
| `title` | Required. |
| `kind` | `list`, `table`, `metric` or `breakdown`. |
| `width` | `full` or `half`. |
| `filter` | The filter model (types, tags, query, author, range, from, to, where, sort). |
| `limit` | Row cap for `list` (default 10) and `table` (default 20); 1 to 200. |
| `columns` | `table` only. Any of `title`, `type`, `date`, `author`, `tags`, or field keys. At most 12. |
| `op`, `field` | `metric` and `breakdown`: `count`, `sum`, `avg`, `min`, `max` and a numeric field. |
| `group_by` | `breakdown` only: a dimension from the aggregation section. |

Invalid views fail the save with an error identifying the view. Result: the saved dashboard (`id`, `name`, `description`, `views` with `title`, `kind`, `width`, `filter`, `limit`, `columns`, `op`, `field`, `group_by`).

```json
{"name": "Money", "views": [
  {"title": "Spent this month", "kind": "metric", "width": "half", "op": "sum", "field": "amount",
   "filter": {"types": ["expense"], "range": "this_month"}},
  {"title": "By category", "kind": "breakdown", "width": "half", "op": "sum", "field": "amount", "group_by": "category",
   "filter": {"types": ["expense"], "range": "this_month"}}]}
```

New collections get an "Overview" dashboard with: Coming up (events, reminders and tasks in `next_30d`, not done), Spent this month, Spending by category, Open debts, Goals (status active) and Recent notes.

## Filter model

`search`, `aggregate`, dashboard views and the REST API all use one set of optional, combinable criteria.

| Criterion | Meaning |
| --- | --- |
| `collection` | Which collection (default resolution if omitted). |
| `types` | Entries of any of these type keys. An unknown key is an error listing the valid keys. |
| `tags` | Entries having all these tags. |
| `query` | Full-text match over title, body, tags and text field values. Supports quoted phrases, `OR` and `-exclusion` (for example `dentist -cancelled`). Uses the language-neutral `simple` configuration: no stemming, so search for the words as written. |
| `author` | The person who created the entry: `"me"`, email, display name or user id. |
| `assignee` | Entries assigned to this person (`"me"`, name, email or user id) or agent (`"agent:<token name or id>"`, `"agent:me"`); `"nobody"` for entries with no assignees. |
| `range` | One relative range (below). Cannot be combined with `from`/`to`. |
| `from`, `to` | Absolute bounds, both inclusive. A date-only `to` covers that whole day. |
| `where` | Conditions on type fields. All must hold. |
| `sort` | Ordering. |
| `limit`, `offset` | Paging. |

The range always applies to the entry's primary date (`at`): the type's date field when it has one, otherwise creation time.

### Relative ranges

Evaluated in the collection's timezone. Weeks start on Monday. `last_Nd` is the N days ending today (including today); `next_Nd` is the N days starting today (so a task due today appears in `next_7d`).

`today`, `yesterday`, `this_week`, `last_week`, `this_month`, `last_month`, `this_year`, `last_7d`, `last_30d`, `next_7d`, `next_30d`, `upcoming` (from now on), `past` (before now).

### Field conditions (`where`)

Each condition is `{"field": "<key>", "op": "<op>", "value": <value>}`. The field must exist in at least one of the selected types (when no `types` are given, all types are considered), and if several types define the same key it must compare the same way in each; otherwise narrow `types`.

| Operator | Meaning | Applies to |
| --- | --- | --- |
| `eq` | Equal | All kinds. Text is case-insensitive; multiselect means "contains this option". |
| `neq` | Not equal | All kinds. |
| `gt`, `gte`, `lt`, `lte` | Ordered comparison | `number`, `money`, `date`, `datetime`. |
| `contains` | Substring (case-insensitive) | `text`, `longtext`, `select`, `url`; for `multiselect`, membership. |
| `exists` | Has a non-null value | All kinds. No `value`. |
| `not_exists` | Missing or null | All kinds. No `value`. |

Value types: numbers for number/money, `true`/`false` for boolean, `YYYY-MM-DD` for date, RFC 3339 or date for datetime, a member reference for person.

Missing values: `neq` and `not_exists` treat a missing value as not equal. So `{"field": "done", "op": "neq", "value": true}` includes entries that have no `done` value at all, which is what you want for "not done yet". By contrast `eq`, `gt` and the other positive comparisons never match a missing value.

### Sorts

| Sort | Meaning |
| --- | --- |
| `date_desc` | Primary date, newest first. Default. |
| `date_asc` | Primary date, oldest first. Use with `upcoming` or `next_7d`. |
| `created_desc` | Most recently created first. |
| `updated_desc` | Most recently updated first. |
| `relevance` | Best text match first. Only valid together with `query`. |

### Limits

`limit` defaults to 20 and is capped at 200; `offset` defaults to 0. `search` always returns `total`, the full number of matches.

## Aggregation

Operations: `count`, `sum`, `avg`, `min`, `max`. The last four need `field`, which must be a `number` or `money` field. Entries without a numeric value for the field are ignored. If the field is money, the result includes `currency` (the field's currency, or the collection's; empty if the selected types disagree).

`group_by` accepts:

- `type`, `tag`, `author`;
- `day`, `week`, `month` of the primary date in the collection's timezone (labels `YYYY-MM-DD`, week starts on Monday, month `YYYY-MM`);
- the key of a `select`, `multiselect`, `person`, `boolean`, `text`, `url` or `date` field.

Ordering: time groups are chronological; all others are ordered by value, largest first. Entries with no value for the grouping field fall into a group labeled `(none)` (`(no tag)` for tags). Grouping by `tag` or a multiselect field counts an entry in each of its groups, so group values can add up to more than `total`. `number`, `money`, `longtext` and `datetime` fields cannot be grouped by.

Example: "What did we spend on groceries this month?"

```json
{"op": "sum", "field": "amount", "types": ["expense"], "range": "this_month",
 "where": [{"field": "category", "op": "eq", "value": "groceries"}]}
```

## Errors

Validation, permission and not-found problems are returned as normal tool results with `isError: true`, not as protocol errors. The message explains how to fix the call, for example:

- unknown type: the error lists the collection's valid type keys;
- bad select value: the error lists the allowed options;
- missing required field: the error names the field (`amount is required`);
- sort `relevance` without a `query`: the error says to add a query or choose another sort;
- read-only token: the error says the token is read-only;
- not found: the same message whether the entry does not exist or you cannot see it;
- unexpected failures: a generic "internal error" message; details are only in the server log.

Treat the message as instructions: fix the parameters and call again. Authentication failures are different: they are HTTP 401 responses on the transport. Request bodies are capped at about twice `MEMI_MAX_UPLOAD_MB` plus 1 MB.

## Tips for agents

- Call `whoami` once per session and `list_types` before the first write in a collection.
- Pick the type from its `description`; fall back to `note` when nothing fits, and put the content in `body`.
- Resolve relative dates yourself and send absolute ones (`2026-03-03`), or send datetimes with an offset. Without an offset the collection's timezone applies.
- Prefer `aggregate` over fetching entries and adding them up.
- To avoid duplicates, `search` for an existing entry before `remember`, and use `update_entry` to change it.
- For "not done" or "still open" use `neq true` rather than `eq false`, which would miss entries that never had the field set.
- Use `me` for the current person in `author` and person fields.
- Ask the user which collection when it matters and there are several; otherwise rely on the default.
