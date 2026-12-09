<p align="center">
  <img src="internal/web/static/logo.svg" alt="Memi logo: four rounded squares in pink, lime, blue and orange" width="96" height="96">
</p>

<h1 align="center">Memi</h1>

<p align="center">
  <strong>One memory for every agent in the house.</strong><br>
  A self-hosted, shared memory for AI agents and the people they work for.
</p>

<p align="center">
  <a href="https://github.com/Dash-AI-Tools/memi/actions/workflows/ci.yml"><img src="https://github.com/Dash-AI-Tools/memi/actions/workflows/ci.yml/badge.svg" alt="CI status"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT license"></a>
  <img src="https://img.shields.io/badge/go-1.26%2B-00ADD8.svg" alt="Go 1.26 or newer">
  <img src="https://img.shields.io/badge/postgres-19-336791.svg" alt="PostgreSQL 19">
</p>

<p align="center">
  <a href="#quick-start-docker-compose">Quick start</a> ·
  <a href="#connect-your-agent">Connect an agent</a> ·
  <a href="docs/mcp.md">MCP tools</a> ·
  <a href="docs/api.md">REST API</a> ·
  <a href="docs/architecture.md">Architecture</a> ·
  <a href="docs/dokploy.md">Deploy</a>
</p>

Memi is one small Go service plus PostgreSQL. Your agents write down what they learn; every agent and every person you share a collection with can read it back, signed with who said it and through which agent.

<p align="center">
  <img src="docs/screenshot.png" alt="Memi's Overview dashboard: upcoming events and tasks with who they are assigned to, this month's spending total, spending by category, open debts, goals and recent notes" width="880">
</p>

## Why

AI agents forget everything between sessions, and each one keeps its own silo. If you use Claude at your desk, Grok on your phone and Cursor in your editor, none of them know what the others were told.

Memi gives all of them one shared place to remember things:

- You (or your whole household) get one memory instead of one per agent.
- Every agent and every person sees the same facts: the dentist appointment, the supermarket receipt, who owes whom.
- Every entry records who wrote it and through which agent, for example "by Luis via Claude Code".
- You stay in control: it runs on your server, in your database.

## Features

**Memory**
- **Typed entries.** Built in: note, event, reminder, task, goal, expense, debt. Add your own types with typed fields (text, number, money, date, datetime, boolean, select, multiselect, person, url).
- **Notes and assignments.** People and agents append any number of attributed notes to an entry. An entry can be assigned to members, agents (API tokens) or both, and filtered by assignee ("me", "agent:me", "nobody").
- **Attachments.** Receipts, photos and PDFs live in PostgreSQL next to the entry, so one database backup captures everything. Optionally, new images can go to a private SeaweedFS bucket instead; Memi keeps the metadata and the access checks.
- **Search and answers.** Full-text search plus structured filters (type, tags, author, assignee, date ranges, field conditions) and aggregation (count, sum, avg, min, max, grouped).

**Sharing**
- **Personal and shared collections.** Everyone gets a private collection; create shared ones (for example "Casa") and invite people as owner, editor or viewer with invite links.
- **Attribution everywhere.** Every entry and note shows who wrote it and through which agent, for example "by Luis via Claude Code".
- **Dashboards.** List, table, metric and breakdown views over saved filters, with a dashboard-wide filter bar. Every collection starts with an Overview dashboard.

**Interfaces**
- **MCP server** at `/mcp`: 16 tools over stateless Streamable HTTP, with personal API tokens (read or write scope). Works with Claude Code, Claude Desktop, Cursor and any MCP client that supports Streamable HTTP.
- **REST API** at `/api/v1` for scripts, phone shortcuts and automations: entries, notes, attachments and aggregation.
- **Web app** for people: feed, entry pages, type and dashboard editors, settings and a guided agent setup. Works without JavaScript.

**Operations**
- Single static binary plus PostgreSQL. No object store, cache or queue. Runs as a non-root distroless container on amd64 and arm64. MIT licensed.

## How it works

```mermaid
flowchart LR
  A["AI agents"] -- "MCP /mcp" --> M
  S["Scripts"] -- "REST /api/v1" --> M
  P["People"] -- "Web app" --> M
  M["memi<br/>(one Go binary)"] --> D[("PostgreSQL")]
```

Three thin adapters (MCP, REST, web) call one domain layer that owns validation, roles, token scope and attribution, so agents, scripts and people follow the same rules. Read more in [docs/architecture.md](docs/architecture.md).

## Quick start (Docker Compose)

You need Docker with the Compose plugin.

```bash
git clone https://github.com/Dash-AI-Tools/memi.git
cd memi
cp .env.example .env
```

Edit `.env` and set `POSTGRES_PASSWORD` to a long random value. You can generate one with:

```bash
openssl rand -hex 24
```

Start it:

```bash
docker compose up -d
```

The first run builds the image from source, which takes a minute or two. Then:

1. Open http://localhost:8080 and sign up. Your account gets a private personal collection.
2. Go to Tokens, create a token (for example "Claude Code", scope `write`) and copy the secret. It is shown only once.
3. Connect your agent (next section) using the setup snippets shown on the token page.

Check that it is healthy: `curl http://localhost:8080/healthz` returns `200` when the database is reachable.

To use the prebuilt image instead of building locally, set `MEMI_IMAGE=ghcr.io/dash-ai-tools/memi:latest` in `.env` and run `docker compose pull memi && docker compose up -d`. (The compose file still contains `build: .`, so a plain `up` builds when the image is not present locally.)

## Connect your agent

Every connection uses the same endpoint, `http://localhost:8080/mcp` (use your public URL if deployed), and an `Authorization: Bearer memi_...` header.

### Claude Code

```bash
claude mcp add --transport http memi http://localhost:8080/mcp \
  --header "Authorization: Bearer memi_..."
```

### Claude Desktop, Cursor and other JSON-configured clients

Add this to the client's MCP configuration (for Cursor, `~/.cursor/mcp.json`; for Claude Desktop, use the connector or config file your version supports):

```json
{
  "mcpServers": {
    "memi": {
      "type": "http",
      "url": "http://localhost:8080/mcp",
      "headers": {
        "Authorization": "Bearer memi_..."
      }
    }
  }
}
```

### Clients that only support stdio

Bridge with `mcp-remote`:

```bash
npx mcp-remote http://localhost:8080/mcp --header "Authorization: Bearer memi_..."
```

Use that command as the server command in the client's config.

### Things to say to your agent

- "Remember we paid 82.40 at the supermarket."
- "What did we spend on groceries this month?"
- "Remind us to renew the car insurance on March 3."
- "What's coming up in the next two weeks?"
- "Mark the car insurance reminder as done."
- "Luis owes me 20 for the concert tickets. Note it as a debt."

The server instructions tell agents to call `whoami` and `list_types` first, so they pick the right type and fields on their own. See [docs/mcp.md](docs/mcp.md) for the full tool reference.

## Household walkthrough

1. Ana signs up and gets her personal collection. She creates a shared collection called "Casa". It comes with the default types and an Overview dashboard.
2. In Casa's settings she creates an invite link with the editor role and sends it to Luis.
3. Luis opens the link, signs up (this works even when open signup is disabled) and joins Casa as an editor.
4. Each of them creates their own token, for example "Claude Code" for Ana and "Grok on phone" for Luis, and connects their agents. They can set Casa as the token's default collection so agents write there without naming it.
5. Luis tells his agent "we paid 82.40 at the supermarket". Ana opens Casa and sees the expense with "by Luis via Grok on phone".
6. The Overview dashboard shows what is coming up, this month's spending and per-category breakdown, open debts, active goals and recent notes. Ana can filter it by author, date range, tags or text.

## Deploy on Dokploy

In short: create a Compose service from this repository, set `POSTGRES_PASSWORD` and `MEMI_BASE_URL` in the Environment tab, add a domain for service `memi` on port `8080` with HTTPS, and deploy. Full steps, backups, updates and troubleshooting are in [docs/dokploy.md](docs/dokploy.md).

## Configuration

Memi is configured with environment variables. With the provided compose file you set them in `.env`. Only `POSTGRES_PASSWORD` is required there; the compose file builds `DATABASE_URL` for you.

| Variable | Default | Description |
| --- | --- | --- |
| `POSTGRES_PASSWORD` | none (required) | Password for the bundled PostgreSQL. Used by the compose file only. |
| `DATABASE_URL` | none (required) | PostgreSQL connection string. Set by the compose file; set it yourself when running the binary directly or using an external database. |
| `MEMI_BASE_URL` | `http://localhost:8080` | Public URL. Used in links and MCP snippets; cookies are marked `Secure` when it starts with `https://`. |
| `MEMI_ADDR` | `:8080` | Listen address. |
| `MEMI_ALLOW_SIGNUP` | `true` | Whether anyone can register without an invite. Invite links work either way. |
| `MEMI_MAX_UPLOAD_MB` | `10` | Maximum attachment size in MB (1 to 1024). |
| `MEMI_DEFAULT_TIMEZONE` | `UTC` | IANA timezone for new collections (for example `Europe/Madrid`). Drives "today", "this month" and so on. |
| `MEMI_DEFAULT_CURRENCY` | `USD` | ISO 4217 code for new collections (for example `EUR`). |
| `MEMI_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. |
| `MEMI_TRUST_PROXY` | `true` | Use the last `X-Forwarded-For` address (the one added by your reverse proxy) as the client address (login throttling, logs). Set `false` if Memi is exposed directly rather than behind a proxy. |
| `MEMI_S3_ENDPOINT`, `MEMI_S3_BUCKET`, `MEMI_S3_ACCESS_KEY`, `MEMI_S3_SECRET_KEY` | none | Optional. Store new image attachments in a private SeaweedFS (S3) bucket. Set all four or none; the endpoint is the S3 gateway URL, such as `http://seaweedfs:8333`. See [docs/dokploy.md](docs/dokploy.md#optional-image-storage-in-seaweedfs). |
| `MEMI_S3_REGION` | `us-east-1` | Region used to sign S3 requests. |
| `MEMI_IMAGE` | `memi:local` | Image name used by the compose file. Set to `ghcr.io/dash-ai-tools/memi:latest` for the prebuilt image. |

Invalid values stop startup with a message naming the variable. Database migrations run automatically at startup.

Existing PostgreSQL 17 installations must follow the [PostgreSQL 19 upgrade guide](docs/postgres-upgrade.md) before redeploying. The stack refuses startup when legacy data has not been migrated and verified.

## Tokens and security

- A token secret starts with `memi_` and is shown exactly once, when you create it. Memi stores only a hash, so a lost token cannot be recovered; create a new one.
- Tokens have a scope: `read` (search and read only) or `write` (read plus create, update, delete). Use `read` for agents that should only look things up.
- Revoke a token on the Tokens page at any time; it stops working immediately. Entries it wrote keep their attribution (the token name is stored on each entry).
- Passwords are stored with bcrypt; session cookies and invite codes are stored hashed.
- Roles apply to agents too: a token acts as its owner, so an editor's token can write to the collections where that person is an editor and a viewer's token can only read.
- After you and your household have signed up, set `MEMI_ALLOW_SIGNUP=false` and redeploy. People can still join through invite links.
- Run Memi behind HTTPS (Dokploy and most reverse proxies do this for you) because tokens and passwords travel in headers and forms.
- Login throttling is in memory and per instance. It resets on restart.
- Backups: everything, including attachments, lives in PostgreSQL (volume `memi-db-pg19` in the compose file). A regular Postgres backup is a complete backup, unless SeaweedFS image storage is enabled; then back up the bucket too. See [docs/dokploy.md](docs/dokploy.md) for `pg_dump` examples.

## REST API

For scripts and automations that do not speak MCP:

```bash
curl -X POST http://localhost:8080/api/v1/entries \
  -H "Authorization: Bearer memi_..." \
  -H "Content-Type: application/json" \
  -d '{"type":"note","title":"Wifi password changed"}'
```

See [docs/api.md](docs/api.md) for every endpoint, the error format (`{"error": {"code", "message", "details"}}`) and status codes.

## Development

Requirements: Go 1.26 or newer and Docker (for the test database).

```bash
make test-db   # starts a throwaway postgres:19-alpine on localhost:55432
make test      # runs go test -race ./... against it
make run       # runs the server (needs DATABASE_URL, see below)
```

To run locally against the test database:

```bash
DATABASE_URL="postgres://memi:memi@localhost:55432/memi?sslmode=disable" make run
```

Other targets: `make build` (binary in `bin/`), `make fmt`, `make lint` (gofmt and go vet). Without `MEMI_TEST_DATABASE_URL` the database-backed tests are skipped.

Repository layout:

```
cmd/memi/              entry point: serve (default), migrate, healthcheck, version
internal/config/       environment parsing and validation
internal/db/           connection pool and embedded migrations
internal/core/         domain layer: users, collections, types, entries, filters,
                       aggregation, attachments, dashboards; owns validation and authorization
internal/mcpserver/    MCP adapter (tools over core)
internal/httpapi/      REST adapter (/api/v1 over core)
internal/web/          server-rendered web app (templates and static assets embedded)
internal/server/       HTTP server, middleware, bearer auth, /healthz
internal/testdb/       per-test PostgreSQL databases for the integration tests
openspec/              specifications (specs/) and change proposals (changes/)
docs/                  architecture, MCP, REST and deployment references
```

Memi uses spec-driven development with [OpenSpec](https://github.com/Fission-AI/OpenSpec). The requirements for every capability live in `openspec/`, and changes are proposed there before code is written. See [CONTRIBUTING.md](CONTRIBUTING.md).

## Documentation

| Document | What is in it |
| --- | --- |
| [docs/architecture.md](docs/architecture.md) | Stack, packages, data model, request flow, security and key design decisions. |
| [docs/mcp.md](docs/mcp.md) | Every MCP tool with parameters and results, the filter model and tips for agents. |
| [docs/api.md](docs/api.md) | Every REST endpoint, error format and status codes. |
| [docs/dokploy.md](docs/dokploy.md) | Deploying on Dokploy, backups, updates and troubleshooting. |
| [DESIGN.md](DESIGN.md) | The web app's visual system. |
| [CONTRIBUTING.md](CONTRIBUTING.md) | How to propose and make changes. |

## License

[MIT](LICENSE)
