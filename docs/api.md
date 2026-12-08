# REST API reference

A plain JSON API for clients that cannot speak MCP: scripts, phone shortcuts, automations. It applies the same token scopes, roles and validation as the [MCP tools](mcp.md), and uses the same [filter model](mcp.md#filter-model).

Base path: `/api/v1`. Examples below use `$MEMI` for your base URL and `$TOKEN` for a token:

```bash
export MEMI=http://localhost:8080
export TOKEN=memi_...
```

## Authentication

Every request needs `Authorization: Bearer $TOKEN`; a 401 response carries `WWW-Authenticate: Bearer realm="memi"`. Unknown paths under `/api/v1/` answer `404 not_found` once authenticated. A `read` token can use `GET` endpoints and `POST /aggregate`; anything that creates, changes or deletes needs a `write` token and, in the collection, the editor or owner role. Collections you are not a member of behave as not found.

## Errors

Errors are JSON:

```json
{"error": {"code": "validation", "message": "amount is required",
           "details": {"amount": "amount is required"}}}
```

`details` is always an object mapping field names to messages; it is empty (`{}`) when the error is not about specific fields.

| HTTP status | `code` | Meaning |
| --- | --- | --- |
| 401 | `unauthorized` | Missing, malformed, unknown or revoked token. |
| 403 | `forbidden` | Read-only token, or your role does not allow the action. |
| 404 | `not_found` | No such resource, or you cannot see it. |
| 409 | `conflict` | The change conflicts with the current state. |
| 413 | `too_large` | Upload exceeds `MEMI_MAX_UPLOAD_MB`, or a JSON body exceeds 1 MB. |
| 422 | `validation` | Invalid input: a bad value, an unknown JSON key, malformed or empty JSON, or conflicting parameters such as `range` with `from`/`to`. `details` maps field names to messages. |
| 429 | `rate_limited` | Too many requests. |
| 500 | `internal` | Unexpected server error. |

JSON request bodies must be a single object of at most 1 MB, and unknown keys are rejected with `422` so that typos do not go unnoticed.

Messages are written to be actionable (for example they list valid type keys or select options).

## Endpoints

### GET /api/v1/me

The authenticated user and token.

```bash
curl -s -H "Authorization: Bearer $TOKEN" $MEMI/api/v1/me
```

Returns `name`, `email`, `token_name`, `scope`, `default_collection` (a slug) and `collections`, your collections with your `role` in each.

```json
{"name": "Luis", "email": "luis@example.com", "token_name": "Grok on phone", "scope": "write",
 "default_collection": "casa",
 "collections": [{"id": "0c7e...", "slug": "casa", "name": "Casa", "description": "", "is_personal": false,
                  "timezone": "Europe/Madrid", "currency": "EUR", "role": "editor", "created_at": "...", "updated_at": "..."}]}
```

### GET /api/v1/collections

Collections you belong to, with role, timezone and currency, as `{"collections": [...]}` (same collection objects as in `/me`).

```bash
curl -s -H "Authorization: Bearer $TOKEN" $MEMI/api/v1/collections
```

### GET /api/v1/collections/{collection}/types

Entry types of a collection, with field definitions, as `{"collection": "<slug>", "currency": "EUR", "types": [...]}`. Each type has `id`, `key`, `name`, `description`, `icon`, `color`, `date_field`, `fields`, `position`, `entry_count`, `created_at` and `updated_at`. `{collection}` is an id, slug or exact name.

```bash
curl -s -H "Authorization: Bearer $TOKEN" $MEMI/api/v1/collections/casa/types
```

### GET /api/v1/entries

Search entries. Query parameters:

| Parameter | Notes |
| --- | --- |
| `collection` | Id, slug or name. Defaults to the token's default collection, otherwise your personal one. |
| `q` | Full-text query (`dentist -cancelled`, quoted phrases, `OR`). |
| `type` | Type key. Repeat for several: `type=event&type=reminder`. |
| `tag` | Tag. Repeat for several; entries must have all. |
| `author` | `me`, email, display name or user id. |
| `assignee` | A person (`me`, email, name, user id), an agent (`agent:<token name or id>`, `agent:me` for the calling token), or `nobody` for unassigned entries. |
| `range` | `today`, `yesterday`, `this_week`, `last_week`, `this_month`, `last_month`, `this_year`, `last_7d`, `last_30d`, `next_7d`, `next_30d`, `upcoming`, `past`. |
| `from`, `to` | Absolute bounds, inclusive (`YYYY-MM-DD` or RFC 3339). Combining them with `range` is a `422` validation error. |
| `sort` | `date_desc` (default), `date_asc`, `created_desc`, `updated_desc`, `relevance` (needs `q`). |
| `limit` | Default 20, maximum 200. Must be a non-negative integer. |
| `offset` | Default 0. Must be a non-negative integer. |

Field conditions (`where`) are not available on this endpoint; use `POST /aggregate` for field-based questions or filter on the client.

```bash
curl -s -H "Authorization: Bearer $TOKEN" \
  "$MEMI/api/v1/entries?type=reminder&range=next_7d&sort=date_asc&limit=10"
```

Response: an object with `entries`, `total` (the number of matches, not the page size) and `offset`. Unlike the MCP `search` tool, bodies are returned in full.

```json
{"entries": [{"id": "5b0c...", "collection_id": "0c7e...", "type": "reminder", "type_name": "Reminder", "type_icon": "...",
              "title": "Renew car insurance", "body": "", "data": {"remind_at": "2026-12-09T09:00:00Z", "done": false},
              "tags": [], "at": "2026-12-09T09:00:00Z", "created_by": "5f2d...", "author_name": "Luis",
              "created_via": "Grok on phone", "token_id": "a1b2...", "created_at": "2026-12-07T10:12:03Z",
              "updated_at": "2026-12-07T10:12:03Z", "attachment_count": 0, "annotation_count": 1,
              "assignees": [{"kind": "person", "id": "5f2d...", "name": "Luis"},
                            {"kind": "agent", "id": "a1b2...", "name": "Grok on phone", "owner": "Luis"}]}],
 "total": 1, "offset": 0}
```

`at` is the primary date and `created_via` the name of the token that wrote the entry (`web` for the web app). Entries last edited by someone also carry `updated_by` and `updated_by_name`.

### POST /api/v1/entries

Create an entry. The body has the same fields as MCP `remember`: `type` (required), `title`, `body`, `data`, `tags`, `date`, `assignees`, plus optional `collection`. `assignees` takes people (`me`, email, name, user id) and agents (`agent:` plus a token name or id, `agent:me`), at most 20. At least one of `title` or `body` is required.

```bash
curl -s -X POST $MEMI/api/v1/entries \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"type":"expense","title":"Supermarket","data":{"amount":82.40,"category":"groceries"},"tags":["weekly"]}'
```

Returns `201` with the created entry (same shape as above) and a `Location: /api/v1/entries/{id}` header. A missing required field returns `422`:

```json
{"error": {"code": "validation", "message": "...", "details": {"amount": "amount is required"}}}
```

### GET /api/v1/entries/{id}

One entry (same shape as in the list) with extra `attachments` and `annotations` arrays. Each attachment has `id`, `entry_id`, `filename`, `content_type`, `size_bytes`, `uploaded_by`, `uploaded_by_name`, `created_at` and a download `url`. Each annotation (note) has `id`, `entry_id`, `text`, `created_by`, `author_name`, `created_via` (token name or `web`), `token_id` and `created_at`, oldest first.

```bash
curl -s -H "Authorization: Bearer $TOKEN" $MEMI/api/v1/entries/$ID
```

### PATCH /api/v1/entries/{id}

Partial update; body like MCP `update_entry` (`type`, `title`, `body`, `data`, `tags`, `date`, `assignees`). Keys in `data` merge into the existing data and `null` clears a field; `assignees` replaces the whole set (`[]` clears it).

```bash
curl -s -X PATCH $MEMI/api/v1/entries/$ID \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"data":{"done":true}}'
```

Returns `200` with the updated entry.

### DELETE /api/v1/entries/{id}

```bash
curl -s -X DELETE -H "Authorization: Bearer $TOKEN" $MEMI/api/v1/entries/$ID
```

Returns `204 No Content` with an empty body. The entry, its attachments and its notes are deleted permanently.

### POST /api/v1/entries/{id}/annotations

Append a note to an entry without changing it. Body: `{"text": "..."}` (1 to 10,000 characters). An entry holds at most 200 notes.

```bash
curl -s -X POST $MEMI/api/v1/entries/$ID/annotations \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"text":"Paid by card, receipt attached"}'
```

Returns `201` with the annotation. Empty or oversized text is a `422`.

### DELETE /api/v1/annotations/{id}

Returns `204`. Only the note's author or an owner of the collection may delete it (`403 forbidden` otherwise). Notes cannot be edited.

### POST /api/v1/entries/{id}/attachments

Upload a file as `multipart/form-data` in the field `file`. Limits: `MEMI_MAX_UPLOAD_MB` per file (default 10 MB, `413 too_large` above it) and 20 attachments per entry.

```bash
curl -s -X POST $MEMI/api/v1/entries/$ID/attachments \
  -H "Authorization: Bearer $TOKEN" -F "file=@receipt.png"
```

Returns `201` with the attachment metadata (`id`, `entry_id`, `filename`, `content_type`, `size_bytes`, `uploaded_by`, `uploaded_by_name`, `created_at`, `url`) and a `Location: /api/v1/attachments/{id}` header. A missing `file` field or a body that is not `multipart/form-data` is a `422`.

### GET /api/v1/attachments/{id}

Download an attachment. Any member of the entry's collection can download. Raster images and PDF are served inline; everything else, including SVG, is sent as a download. The response sets `X-Content-Type-Options: nosniff` and a restrictive `Content-Security-Policy`.

```bash
curl -s -H "Authorization: Bearer $TOKEN" -o receipt.png $MEMI/api/v1/attachments/$ATT_ID
```

### POST /api/v1/aggregate

Aggregate over entries matching a filter. The body matches MCP `aggregate`: `op` (`count`, `sum`, `avg`, `min`, `max`), `field` (numeric, for everything but `count`), `group_by` (`type`, `tag`, `author`, `day`, `week`, `month` or a field key) and the filter model (`collection`, `query`, `types`, `tags`, `author`, `range`, `from`, `to`, `where`). Unlike `GET /entries`, the body is JSON, so `where` conditions are available. `op` defaults to `count` when omitted.

```bash
curl -s -X POST $MEMI/api/v1/aggregate \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"op":"sum","field":"amount","types":["expense"],"range":"this_month","group_by":"category"}'
```

Response:

```json
{"op": "sum", "field": "amount", "group_by": "category", "total": 163.9, "count": 4, "currency": "EUR",
 "groups": [{"key": "groceries", "label": "groceries", "value": 140.8, "count": 3},
            {"key": "health", "label": "health", "value": 23.1, "count": 1}]}
```

See [Aggregation in the MCP reference](mcp.md#aggregation) for ordering and grouping rules.

## Not in the REST API

Entry type management, dashboards, collections, members, invites and tokens are available in the web app and (for types and dashboards) through MCP tools. The REST API covers reading and writing entries, attachments and aggregation.
