# Spec Delta

## Purpose
Offer a plain JSON HTTP API with the same token authentication and rules as MCP, for clients that cannot speak MCP (scripts, phone shortcuts, automations).

## ADDED Requirements

### Requirement: Versioned JSON API
The system SHALL expose JSON endpoints under `/api/v1` authenticated with `Authorization: Bearer <api token>`, applying the same scopes, roles and validation as MCP. JSON request bodies SHALL reject unknown keys with a validation error (422).

#### Scenario: Unknown JSON key
- **WHEN** a client POSTs `{"type":"note","titel":"typo"}` to `/api/v1/entries`
- **THEN** the response is 422 with code "validation"

### Requirement: API read endpoints
The API SHALL provide these read endpoints:
- `GET /api/v1/me`
- `GET /api/v1/collections`
- `GET /api/v1/collections/{collection}/types`
- `GET /api/v1/entries` (filter criteria as query parameters: collection, q, type (repeatable), tag (repeatable), author, range, from, to, sort, limit, offset)
- `GET /api/v1/entries/{id}`
- `GET /api/v1/attachments/{id}` (download)

#### Scenario: Search entries
- **WHEN** a client GETs `/api/v1/entries?type=reminder&range=next_7d`
- **THEN** the response lists the matching entries and the total number of matches

### Requirement: API write endpoints
The API SHALL provide these endpoints for changing data and computing aggregates:
- `POST /api/v1/entries` (body like MCP `remember`)
- `PATCH|DELETE /api/v1/entries/{id}`
- `POST /api/v1/entries/{id}/attachments` (multipart field `file`)
- `POST /api/v1/aggregate` (body like MCP `aggregate`)

#### Scenario: Create entry with curl
- **WHEN** a client POSTs `{"type":"note","title":"Wifi password changed"}` to `/api/v1/entries` with a write token
- **THEN** the response is 201 with the created entry as JSON

#### Scenario: Delete entry
- **WHEN** a client sends `DELETE /api/v1/entries/{id}` with a write token for an entry it may delete
- **THEN** the response is 204 with no body

#### Scenario: Validation error shape
- **WHEN** a client POSTs an expense without amount
- **THEN** the response is 422 with code "validation" and details naming the "amount" field

#### Scenario: No token
- **WHEN** a request to `/api/v1/entries` has no bearer token
- **THEN** the response is 401 with code "unauthorized"

### Requirement: JSON error format
API errors SHALL be JSON objects `{"error": {"code": "...", "message": "...", "details": {...}}}` where `details` maps field names to messages. The codes SHALL be `unauthorized` (401), `forbidden` (403), `not_found` (404), `conflict` (409), `too_large` (413), `validation` (422), `rate_limited` (429) and `internal` (500).

#### Scenario: Oversized upload
- **WHEN** a client uploads an attachment larger than the configured maximum
- **THEN** the response is 413 with code "too_large"
