# Tasks

## 1. Scaffolding and platform

- [x] 1.1 Create Go module `github.com/Dash-AI-Tools/memi` (go 1.26 directive), repo layout from design D1, `.gitignore`, `Makefile` (build, run, test-db, test, lint) and add pgx, MCP go-sdk and x/crypto; verify `go build ./...` succeeds
- [x] 1.2 Implement `internal/config` with all variables from the deployment spec and validation errors naming the variable; verify unit tests for defaults, invalid values and missing `DATABASE_URL`
- [x] 1.3 Implement `internal/db` pool + embedded migrations runner with advisory lock and per-file transactions, and `0001_init.sql` per design D3; verify a test that migrates a fresh database twice (idempotent) and that concurrent `Migrate` calls do not fail
- [x] 1.4 Implement test DB helper (`MEMI_TEST_DATABASE_URL`, per-package database create/drop, skip when unset); verify `make test-db && make test` runs and passes

## 2. Identity and collections (core)

- [x] 2.1 Implement `core.Error`, `Actor`, `Service`, UUID validation helpers; verify unit tests for error kinds and malformed ids mapping to NotFound
- [x] 2.2 Implement registration (transaction: user, personal collection, owner membership, seeded types and Overview dashboard), login with bcrypt, sessions (create/lookup/delete/expire), change name/password (ending other sessions); verify integration tests for each identity-auth scenario that core owns (duplicate email any case, weak password, wrong credentials, logout invalidation, password change)
- [x] 2.3 Implement API tokens (create with `memi_` secret shown once, list, revoke, authenticate by hash, throttled last_used_at, read scope enforcement on writes); verify tests for valid/revoked/malformed tokens and read-only write refusal
- [x] 2.4 Implement collections (create shared with unique slug, tz/currency defaults, settings update, delete shared, personal protections), membership roles (change role, remove, leave, last-owner protection), invites (create/list/revoke/accept, 7-day expiry, single use, not for personal), default collection resolution by id/slug/name; verify tests for every collections spec scenario including non-member NotFound

## 3. Types, entries, search, aggregation, attachments, dashboards (core)

- [x] 3.1 Implement entry type definitions: key/field validation, all field kinds, default seeds exactly as the entry-types spec, create/update/delete (refuse when in use, report count); verify tests for invalid keys, duplicate keys, delete in use, removed-field retention
- [x] 3.2 Implement entry data validation and coercion (required, kinds, select/multiselect options, person resolution from id/email/name/"me", numeric strings, datetime in collection tz, unknown keys) and primary date derivation; verify table-driven tests per kind and error messages listing options/keys
- [x] 3.3 Implement entry create/get/update (partial merge, null clears, type change)/delete with attribution (`created_by`, `token_id`, `created_via`, `updated_by`) and tag normalization/limits; verify tests for the memory-entries content, attribution and lifecycle scenarios
- [x] 3.4 Implement the shared filter model and SQL compiler (types, tags, websearch query, author, absolute and all relative ranges in collection tz, where operators incl. missing-value semantics, sorts incl. relevance, limit/offset caps, total count); verify tests for each relative range boundary (week starts Monday), each operator, unknown type error listing keys, and injection-safe field keys
- [x] 3.5 Implement aggregation (count/sum/avg/min/max; group by type/tag/author/field/day/week/month; ordering rules; total; non-numeric field error); verify tests for monthly spend by category and time-group chronological order
- [x] 3.6 Implement attachments in core (add with size and per-entry limits, list metadata without content, read content with access check, delete; cascade on entry/collection delete); verify tests for limits, non-member NotFound and cascade
- [x] 3.7 Implement dashboards (validate views: kinds, widths, max 24, filters, numeric fields for metric/breakdown, columns; create/replace/delete/list; compute results with dashboard-wide overrides where the override range replaces view ranges) and the seeded Overview; verify tests that the starter dashboard computes on an empty collection without errors and override semantics

## 4. Agent and API adapters

- [x] 4.1 Implement `internal/server` (mux, request logging, panic recovery, security headers, `/healthz` 200/503, bearer-token middleware resolving `core.Actor`, graceful shutdown) and `cmd/memi` subcommands `serve`, `migrate`, `healthcheck`, `version`; verify `go run ./cmd/memi` serves `/healthz` against the test DB and `memi healthcheck` exits 0/1 appropriately
- [x] 4.2 Implement `internal/mcpserver` with instructions and every tool in the agent-mcp spec (typed inputs with jsonschema descriptions, structured output + text, core errors as isError results); verify httptest tests using the go-sdk client with a bearer header: 401 without token, whoami, list_types, remember, search, update_entry, aggregate, attach_file, get_dashboard, save_type, read-only token refusal, unknown type error listing keys
- [x] 4.3 Implement `internal/httpapi` endpoints and JSON error shape from the rest-api spec; verify httptest tests for create (201), validation (422 with field details), no token (401), list with query params, attachment upload/download, aggregate

## 5. Web app

- [x] 5.1 Implement layout, stylesheet, app.js, landing page (product explanation, MCP example, self-host instructions, sign in/up, repo link), and auth pages (signup incl. invite-only mode, login with throttling, logout) with `http.CrossOriginProtection`; verify httptest tests for signup/login/logout flow, closed signup, throttling, cross-origin POST 403
- [x] 5.2 Implement collection feed with filter bar, entry create/edit forms generated from type fields with error re-rendering, entry detail with formatted values and attribution, delete, attachment upload/download (`/files/{id}` with session or bearer, safe Content-Disposition, nosniff) and delete; verify httptest tests for create-with-validation-error re-render, attachment download headers, non-member 404
- [x] 5.3 Implement type management pages (list, create, edit field rows incl. options/currency/date field, delete when unused); verify httptest test adding a field then seeing it in the entry form
- [x] 5.4 Implement dashboard pages (list, view with dashboard-wide filter bar reflected in URL, create/edit via per-view forms and advanced JSON, delete) rendering list/table/metric/breakdown views; verify httptest test that Overview renders on a new collection and author filter narrows results
- [x] 5.5 Implement collection create/settings/members/invites/leave/delete pages, invite accept flow (signed in and signed out, invite-only signup), token management with one-time secret and Claude Code / MCP JSON / curl snippets, account page; verify httptest tests for invite join, token creation showing snippet with base URL, last-owner protection message

## 6. Packaging, docs and OSS

- [ ] 6.1 Add Dockerfile, `.dockerignore`, `docker-compose.yml`, `docker-compose.override.yml`, `.env.example` per design D8; verify `docker compose up -d --build` serves `http://localhost:8080`, `/healthz` is 200 and the container reports healthy
- [ ] 6.2 Add GitHub Actions CI (test with postgres service; multi-arch GHCR image on main/tags); verify workflow YAML passes `actionlint` or a dry review and `go test ./...` passes locally with the same env
- [ ] 6.3 Write README (features, screenshots placeholder, quick start, MCP client setup for Claude Code / Claude Desktop / Cursor / generic, configuration table, household walkthrough, development) plus `docs/dokploy.md`, `docs/mcp.md` (tool reference), LICENSE (MIT), CONTRIBUTING.md; verify every command in the README quick start was executed successfully

## 7. Integration verification

- [ ] 7.1 End-to-end on the composed stack: sign up two users, create "Casa", invite and join, create tokens, connect via MCP (SDK client or `claude mcp add`), remember expenses/reminders from both, aggregate spend by category, open Overview in the browser and confirm attribution and filters; record results in the change notes
- [ ] 7.2 Run `openspec validate bootstrap-memi --strict`, `go vet ./...`, full test suite; verify all pass

## Workflow follow-up

- Archive the change with `openspec archive bootstrap-memi` after the user reviews and accepts it.
