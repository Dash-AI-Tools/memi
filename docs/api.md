# REST API reference

A plain JSON API for clients that cannot speak MCP: scripts, phone shortcuts, automations. It applies the same token scopes, roles and validation as the [MCP tools](mcp.md), and uses the same [filter model](mcp.md#filter-model).

Base path: `/api/v1`. Examples below use `$MEMI` for your base URL and `$TOKEN` for a token:

```bash
export MEMI=http://localhost:8080
export TOKEN=memi_...
```

## Authentication

Every request needs `Authorization: Bearer $TOKEN`. A `read` token can use `GET` endpoints and `POST /aggregate`; anything that creates, changes or deletes needs a `write` token and, in the collection, the editor or owner role. Collections you are not a member of behave as not found.

## Errors

Errors are JSON:

```json
{"error": {"code": "validation", "message": "amount is required",
           "details": {"amount": "amount is required"}}}
```

| HTTP status | `code` | Meaning |
| --- | --- | --- |
| 401 | `unauthorized` | Missing, malformed, unknown or revoked token. |
| 403 | `forbidden` | Read-only token, or your role does not allow the action. |
| 404 | `not_found` | No such resource, or you cannot see it. |
| 422 | `validation` | Invalid input. `details` maps field names to messages. |
| 413 | `too_large` | Upload exceeds `MEMI_MAX_UPLOAD_MB`. |
| 500 | `internal` | Unexpected server error. |

Messages are written to be actionable (for example they list valid type keys or select options).

## Endpoints

### GET /api/v1/me

The authenticated user and token.

```bash
curl -s -H "Authorization: Bearer $TOKEN" $MEMI/api/v1/me
```

Returns name, email, token name, scope, default collection and your collections with roles.

### GET /api/v1/collections

Collections you belong to, with role, timezone and currency.

```bash
curl -s -H "Authorization: Bearer $TOKEN" $MEMI/api/v1/collections
```

### GET /api/v1/collections/{collection}/types

Entry types of a collection, with field definitions. `{collection}` is an id, slug or exact name.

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
| `range` | `today`, `yesterday`, `this_week`, `last_week`, `this_month`, `last_month`, `this_year`, `last_7d`, `last_30d`, `next_7d`, `next_30d`, `upcoming`, `past`. |
| `from`, `to` | Absolute bounds, inclusive (`YYYY-MM-DD` or RFC 3339). Not with `range`. |
| `sort` | `date_desc` (default), `date_asc`, `created_desc`, `updated_desc`, `relevance` (needs `q`). |
| `limit` | Default 20, maximum 200. |
| `offset` | Default 0. |

Field conditions (`where`) are not available on this endpoint; use `POST /aggregate` for field-based questions or filter on the client.

```bash
curl -s -H "Authorization: Bearer $TOKEN" \
  "$MEMI/api/v1/entries?type=reminder&range=next_7d&sort=date_asc&limit=10"
```

Response: an object with `entries` and `total` (the number of matches, not the page size).

### POST /api/v1/entries

Create an entry. The body matches MCP `remember`: `type` (required), `title`, `body`, `data`, `tags`, `date`, plus optional `collection`. At least one of `title` or `body` is required.

```bash
curl -s -X POST $MEMI/api/v1/entries \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"type":"expense","title":"Supermarket","data":{"amount":82.40,"category":"groceries"},"tags":["weekly"]}'
```

Returns `201` with the created entry. A missing required field returns `422`:

```json
{"error": {"code": "validation", "message": "...", "details": {"amount": "amount is required"}}}
```

### GET /api/v1/entries/{id}

One entry with full body, data, tags, attribution and attachment metadata (each attachment has a download `url`).

```bash
curl -s -H "Authorization: Bearer $TOKEN" $MEMI/api/v1/entries/$ID
```

### PATCH /api/v1/entries/{id}

Partial update; body like MCP `update_entry` (`type`, `title`, `body`, `data`, `tags`, `date`). Keys in `data` merge into the existing data and `null` clears a field.

```bash
curl -s -X PATCH $MEMI/api/v1/entries/$ID \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"data":{"done":true}}'
```

Returns the updated entry.

### DELETE /api/v1/entries/{id}

```bash
curl -s -X DELETE -H "Authorization: Bearer $TOKEN" $MEMI/api/v1/entries/$ID
```

The entry and its attachments are deleted permanently.

### POST /api/v1/entries/{id}/attachments

Upload a file as `multipart/form-data` in the field `file`. Limits: `MEMI_MAX_UPLOAD_MB` per file (default 10 MB, `413 too_large` above it) and 20 attachments per entry.

```bash
curl -s -X POST $MEMI/api/v1/entries/$ID/attachments \
  -H "Authorization: Bearer $TOKEN" -F "file=@receipt.png"
```

Returns the attachment metadata (id, filename, content type, size, uploader, `url`).

### GET /api/v1/attachments/{id}

Download an attachment. Any member of the entry's collection can download. Images and PDF are served inline; everything else as a download. The response sets `X-Content-Type-Options: nosniff`.

```bash
curl -s -H "Authorization: Bearer $TOKEN" -o receipt.png $MEMI/api/v1/attachments/$ATT_ID
```

### POST /api/v1/aggregate

Aggregate over entries matching a filter. The body matches MCP `aggregate`: `op` (`count`, `sum`, `avg`, `min`, `max`), `field` (numeric, for everything but `count`), `group_by` (`type`, `tag`, `author`, `day`, `week`, `month` or a field key) and the filter model (`collection`, `query`, `types`, `tags`, `author`, `range`, `from`, `to`, `where`).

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
