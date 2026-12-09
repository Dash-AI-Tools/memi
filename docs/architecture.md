# Architecture and stack

Memi is one Go binary in front of one PostgreSQL database. The binary serves three interfaces: an MCP server for agents, a JSON REST API for scripts, and a server-rendered web app for people. All three call the same domain layer, so every rule (validation, roles, token scope, attribution) is written once.

```mermaid
flowchart LR
  subgraph Clients
    A["AI agents<br/>Claude, Cursor, Grok…"]
    S["Scripts and shortcuts"]
    P["People<br/>(browser)"]
  end
  subgraph memi["memi (single Go binary)"]
    direction TB
    SRV["internal/server<br/>routing, middleware, /healthz"]
    MCP["internal/mcpserver<br/>/mcp"]
    API["internal/httpapi<br/>/api/v1"]
    WEB["internal/web<br/>/ (HTML)"]
    CORE["internal/core<br/>domain: rules, auth, queries"]
    DB["internal/db<br/>pool + embedded migrations"]
    SRV --> MCP & API & WEB
    MCP & API & WEB --> CORE
    CORE --> DB
  end
  PG[("PostgreSQL 19<br/>data, search index, files")]
  A -- "Streamable HTTP + Bearer token" --> SRV
  S -- "JSON + Bearer token" --> SRV
  P -- "HTML forms + session cookie" --> SRV
  DB --> PG
```

## Stack

| Layer | Choice | Notes |
| --- | --- | --- |
| Language | Go 1.26+ | Standard library `net/http` routing (method + path patterns), `html/template`, `log/slog`, `embed`. |
| Database | PostgreSQL 19 | The main stateful dependency. Holds data, the full-text index and attachment bytes (except images when object storage is enabled). |
| Object storage (optional) | SeaweedFS S3 gateway via [minio-go](https://github.com/minio/minio-go) | Private bucket for new image attachments when `MEMI_S3_*` is set. Never exposed to clients. |
| DB driver | [pgx v5](https://github.com/jackc/pgx) (`pgxpool`) | Plain SQL, no ORM. Every value is a bound parameter. |
| MCP | [modelcontextprotocol/go-sdk](https://github.com/modelcontextprotocol/go-sdk) | Stateless Streamable HTTP; tool input schemas are generated from Go structs. |
| Passwords | `golang.org/x/crypto/bcrypt` | Cost 12. |
| Web UI | Server-rendered HTML, one CSS file, one small JS file | Works without JavaScript; JS only adds shortcuts, copy buttons and the onboarding poller. Rubik is self-hosted (OFL). No build step, no npm. |
| Container | Multi-stage Dockerfile, `distroless/static:nonroot` | Static binary (`CGO_ENABLED=0`), runs as non-root, built for `linux/amd64` and `linux/arm64`. |
| Deploy | Docker Compose (Dokploy-ready) | `db` + `memi` services, one volume. See [dokploy.md](dokploy.md). |
| CI | GitHub Actions | gofmt, `go vet`, `go test -race` against Postgres; pushes images to GHCR on `main` and tags. |
| Specs | [OpenSpec](https://github.com/Fission-AI/OpenSpec) | Requirements per capability in `openspec/specs/`, changes in `openspec/changes/`. |

Four direct Go dependencies: pgx, the MCP SDK, `x/crypto` and minio-go (only used when object storage is configured). There is no cache, queue or external auth provider.

## Packages

```
cmd/memi            main: serve | migrate | healthcheck | version
internal/config     reads and validates MEMI_* environment variables
internal/server     http.Server, mux mounting, logging, panic recovery, security headers, bearer auth, /healthz
internal/core       the domain layer (everything below goes through it)
internal/db         pgx pool, embedded SQL migrations under an advisory lock
internal/mcpserver  MCP tools: thin wrappers that decode arguments, call core and render text + structured output
internal/httpapi    REST endpoints: decode JSON, call core, encode JSON or the error shape
internal/web        page handlers, templates and static assets (all embedded in the binary)
internal/testdb     per-test databases for the integration tests
```

The dependency rule is one-way: adapters (`mcpserver`, `httpapi`, `web`) depend on `core`; `core` depends only on `db`'s pool type and the standard library. Adapters never write SQL.

### The domain layer (`internal/core`)

`core.Service` is the single entry point. Every operation takes a `context.Context` and an `Actor`:

```go
type Actor struct {
    UserID    string
    TokenID   string // empty for browser sessions
    TokenName string // recorded as "via" on what the actor writes
    Scope     Scope  // read or write; browser sessions are write
}
```

Each method authorizes first (token scope, then the actor's role in the collection), then validates, then runs SQL. Errors are typed (`NotFound`, `Forbidden`, `Validation` with per-field messages, `Conflict`, `TooLarge`, `RateLimited`, `Unauthorized`); each adapter maps them to its own form: MCP tool errors, REST status codes plus `{"error": {...}}`, or form messages in the web app. Collections the actor cannot see always look like `NotFound`, never `Forbidden`.

| Area | Files | What it owns |
| --- | --- | --- |
| Identity | `users.go`, `sessions.go`, `tokens.go`, `ratelimit.go` | Sign-up and login (bcrypt), 30-day sessions stored hashed, API tokens (`memi_` + 52 base32 chars, SHA-256 hash stored, shown once), login throttling. |
| Collections | `collections.go`, `members.go`, `invites.go`, `seed.go` | Personal and shared collections, roles (owner, editor, viewer), last-owner protection, invite links (hashed codes, expiry), seeding default types and the Overview dashboard. |
| Types | `types.go`, `typedefs.go` | Per-collection entry types with typed fields (text, number, money, date, datetime, boolean, select, multiselect, person, url) and an optional date field. |
| Entries | `entries.go`, `validate.go` | Create, update (merge semantics), delete; coercion of field values; person references (`me`, email, name, id); the primary date (`at`). |
| Notes and assignees | `annotations.go`, `assignees.go` | Attributed notes appended to entries; assignee sets of people and agents, cleaned up when tokens are revoked or members leave. |
| Attachments | `attachments.go`, `objects.go` | Content-type sniffing, size and count limits; bytes in `bytea` or, for raster images when an `ObjectStore` is configured, in the bucket; background purge of deleted objects. |
| Querying | `filter.go`, `ranges.go`, `aggregate.go` | The shared filter model compiled to parameterized SQL; relative date ranges in the collection's timezone; count, sum, avg, min, max with grouping. |
| Dashboards | `dashboards.go`, `viewdefs.go` | Saved views (list, table, metric, breakdown) over filters, plus dashboard-wide overrides. |

### One filter model

Search, aggregation, dashboard views, the MCP `search` tool, `GET /api/v1/entries` and the web feed all use the same `core.Filter` (collection, types, tags, text query, author, assignee, date range, field conditions, sort, paging). `env.compile` validates it against the collection's types and members and turns it into SQL conditions over `entries e` with positional parameters. Unknown type keys, fields, people or agents fail with a message that lists the valid values, which lets agents correct themselves.

## Data model

```mermaid
erDiagram
  users ||--o{ sessions : has
  users ||--o{ api_tokens : owns
  users ||--o{ collection_members : joins
  collections ||--o{ collection_members : has
  collections ||--o{ invites : issues
  collections ||--o{ entry_types : defines
  collections ||--o{ entries : holds
  collections ||--o{ dashboards : has
  entry_types ||--o{ entries : types
  entries ||--o{ attachments : has
  entries ||--o{ entry_annotations : has
  entries ||--o{ entry_assignees : "assigned to"
  users ||--o{ entry_assignees : "person"
  api_tokens ||--o{ entry_assignees : "agent"
  api_tokens ||--o{ entries : "wrote via"
```

- **entries** keep the title, body, tags and a `data` JSONB object with the type's field values. `at` is the primary date: the type's date field when it has one, otherwise creation time. A generated `tsvector` column (title and tags weighted A, body B, text fields C, `simple` configuration) backs full-text search; GIN indexes cover the search vector, tags and `data`.
- **Attribution** is on every write: `created_by` (the user) plus `token_id` and `created_via` (the token name, or `web`). Revoking a token keeps the stored name, so old entries still read "by Luis via Grok on phone".
- **Attachments** live in the database, so one `pg_dump` is a complete backup, unless object storage is enabled: then new raster images keep only metadata and a `storage_key` in `attachments` (a check constraint allows exactly one of `content` and `storage_key`). An `AFTER DELETE` trigger queues each removed key in `attachment_object_deletions`, which covers cascades from entries and collections; `memi serve` deletes queued objects in the background (`FOR UPDATE SKIP LOCKED`, safe with several instances).
- **Times** are stored as `timestamptz` (UTC). Each collection has an IANA timezone and an ISO 4217 currency; "today", "this week" and date-only values are interpreted in that timezone.

Migrations are plain SQL files embedded in the binary (`internal/db/migrations/NNNN_name.sql`). `memi serve` applies pending ones at start-up, one transaction per file, under a PostgreSQL advisory lock so concurrent instances do not race. `memi migrate` runs them on their own.

## Requests and security

| Path | Handler | Authentication |
| --- | --- | --- |
| `/mcp` | `mcpserver` | `Authorization: Bearer memi_…` |
| `/api/v1/…` | `httpapi` | `Authorization: Bearer memi_…` |
| `/healthz` | `server` | none; pings the database (2 s timeout) |
| everything else | `web` | session cookie (`HttpOnly`, `SameSite=Lax`, `Secure` behind HTTPS) |

- **Middleware** (outermost first): panic recovery, security headers (`nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: same-origin`, a restrictive `Permissions-Policy`, and HSTS when the base URL is HTTPS), request logging (method, path, status, bytes, duration; invite codes are never logged).
- **Web app:** a strict Content-Security-Policy (`script-src 'self'`, `style-src 'self'`, only inline style *attributes* for bar widths, `frame-ancestors 'none'`), and Go's `http.CrossOriginProtection` rejecting cross-origin form posts. Templates are `html/template`, so output is escaped by context.
- **Tokens:** read-scope tokens are refused before any write. A token acts as its owner, so roles apply to agents too. Tokens can only be created from a browser session, never with another token.
- **Login throttling:** 10 failures per 15 minutes, counted per email and per client address, in memory and per instance. Behind a proxy the client address is the last `X-Forwarded-For` entry (the one the proxy appended), so clients cannot spoof it.
- **Limits:** JSON bodies up to 1 MB with unknown keys rejected; attachments up to `MEMI_MAX_UPLOAD_MB` and 20 per entry; 300-character titles, 100,000-character bodies, 32 tags; notes up to 10,000 characters and 200 per entry; 20 assignees per entry; page size up to 200.
- **Server timeouts:** 10 s to read headers, 2 min idle, no write timeout (MCP responses stream), 15 s graceful shutdown on SIGINT/SIGTERM.

## The MCP server

The MCP endpoint runs the official Go SDK in **stateless** Streamable HTTP mode: no server-side session, so restarts and multiple replicas need no sticky routing. Each request is authenticated with the bearer token and the tools run as that token's `Actor`. Tools return both structured content (typed Go structs with JSON Schema descriptions on every field) and a compact text rendering for clients that only read text. The `initialize` result carries instructions that teach agents the workflow (`whoami`, then `list_types`, search before creating, `annotate` for follow-ups). See [mcp.md](mcp.md).

## The web app

Server-rendered pages per collection: feed with search and filters, entry pages with notes and attachments, type editor, dashboards and editor, settings, invites, tokens and a guided agent setup that polls until the first agent call arrives. Every page works without JavaScript. Templates, CSS, JS, the logo and the Rubik font files are embedded with `embed` and served with content-hashed URLs (`?v=…`) and long cache lifetimes. The visual system is documented in [DESIGN.md](../DESIGN.md).

## Deployment

```mermaid
flowchart LR
  U["Browser / agent"] -- HTTPS --> RP["Reverse proxy<br/>(Dokploy Traefik, Caddy…)"]
  RP -- "HTTP :8080" --> M["memi container<br/>distroless, non-root"]
  M -- "TCP 5432" --> D[("db container<br/>postgres:19-alpine")]
  D --- V[("volume memi-db-pg19")]
```

- The image is a single static binary; the container health check runs `memi healthcheck`, which calls `/healthz`.
- `docker-compose.yml` binds no host ports (the proxy routes to service `memi` on 8080); `docker-compose.override.yml` publishes 8080 for local use.
- Scale: one instance is the expected setup for a household or small team. More instances work against the same database (stateless MCP, sessions in Postgres, migrations under a lock); only the login throttle is per instance.
- Backups: back up the live `memi-db-pg19` volume or run `pg_dump`, plus the SeaweedFS bucket when object storage is enabled. See [dokploy.md](dokploy.md).
- Object storage (optional): Memi reaches the SeaweedFS S3 gateway over the internal network with a bucket-scoped key. Uploads write the object before committing the row; an outage makes image uploads and downloads return 503 without affecting anything else. See [dokploy.md](dokploy.md#optional-image-storage-in-seaweedfs).

PostgreSQL 19 mounts `memi-db-pg19` at `/var/lib/postgresql` and uses the image's version-specific PGDATA. The legacy `memi-db` volume remains read-only at `/legacy-data`; a Compose startup guard requires a verified restore acknowledgement when legacy data is present. See [the major-version upgrade procedure](postgres-upgrade.md). Application migrations and pgx connections retain their existing ownership.

## Testing

- `make test-db` starts a throwaway `postgres:19-alpine` on `localhost:55432`; `make test` runs `go test -race ./...` with `MEMI_TEST_DATABASE_URL` set. Without it, database-backed tests are skipped.
- `internal/testdb` gives each test its own freshly migrated database, so tests never share state.
- Core tests cover rules directly; adapter tests drive the real handlers: an MCP client over HTTP, REST requests through `httptest`, and a cookie-carrying browser for the web app (including CSRF, escaping and role checks).
- `scripts/e2e-household.sh` runs the two-person household walkthrough against a running instance.

## Key decisions

- **One domain layer, three thin adapters.** Agents, scripts and people get identical rules and errors; adding an interface does not duplicate logic.
- **Postgres for everything, with one opt-in exception.** Search, JSONB fields, files and sessions in one database keep operations to a single backup and no extra services. Operators who prefer to keep image bytes out of the database can enable SeaweedFS storage; Memi still owns the metadata and every access check, and serves images through its own URLs.
- **Typed entries, user-defined types.** Agents get a schema to aim at (and errors that name the valid fields) without a fixed product schema.
- **Attribution everywhere.** Every entry and note records the person and the agent, because a shared memory is only trusted if you can see who said what.
- **Stateless MCP.** No session affinity, simple restarts and deploys.
- **No front-end build.** Plain templates and CSS keep the binary self-contained and the UI usable without JavaScript.
