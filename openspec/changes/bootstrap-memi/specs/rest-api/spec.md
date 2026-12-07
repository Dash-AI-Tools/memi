# Spec Delta

## Purpose
Offer a plain JSON HTTP API with the same token authentication and rules as MCP, for clients that cannot speak MCP (scripts, phone shortcuts, automations).

## ADDED Requirements

### Requirement: Versioned JSON API
The system SHALL expose JSON endpoints under `/api/v1` authenticated with `Authorization: Bearer <api token>`, applying the same scopes, roles and validation as MCP. Errors SHALL be JSON objects `{"error": {"code": "...", "message": "...", "details": {...}}}` with codes `unauthorized` (401), `forbidden` (403), `not_found` (404), `validation` (422), `too_large` (413), `internal` (500).

Endpoints:
- `GET /api/v1/me`
- `GET /api/v1/collections`
- `GET /api/v1/collections/{collection}/types`
- `GET /api/v1/entries` (filter criteria as query parameters: collection, q, type (repeatable), tag (repeatable), author, range, from, to, sort, limit, offset)
- `POST /api/v1/entries` (body like MCP `remember`)
- `GET|PATCH|DELETE /api/v1/entries/{id}`
- `POST /api/v1/entries/{id}/attachments` (multipart field `file`)
- `GET /api/v1/attachments/{id}` (download)
- `POST /api/v1/aggregate` (body like MCP `aggregate`)

#### Scenario: Create entry with curl
- **WHEN** a client POSTs `{"type":"note","title":"Wifi password changed"}` to `/api/v1/entries` with a write token
- **THEN** the response is 201 with the created entry as JSON

#### Scenario: Validation error shape
- **WHEN** a client POSTs an expense without amount
- **THEN** the response is 422 with code "validation" and details naming the "amount" field

#### Scenario: No token
- **WHEN** a request to `/api/v1/entries` has no bearer token
- **THEN** the response is 401 with code "unauthorized"
