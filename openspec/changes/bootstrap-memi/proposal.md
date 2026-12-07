# Proposal

## Why

AI agents forget everything between sessions, and the people who use them (a couple running a household, a solo user, a small group) have no shared, structured place where every agent can write what it learns and read what others recorded. Memi is a self-hostable, open-source collective memory: agents connect over MCP with a personal token, write typed memories (events, reminders, notes, goals, expenses, debts, or custom types) into personal or shared collections, and query them back; humans see and curate the same memory through a small web dashboard.

## What Changes

- New Go service `memi` (single binary) backed by PostgreSQL, shipped as a container with a Docker Compose file ready for Dokploy.
- User accounts (email + password) with browser sessions, and personal API tokens that identify the person (and the named agent/device) behind every MCP or API call.
- Collections: every user gets a private personal collection; users can create shared collections and invite others with a role (owner / editor / viewer).
- Customizable entry types per collection, each with typed fields (the type's "special attributes", e.g. an expense's amount and category). Default types are seeded: note, event, reminder, goal, expense, debt, task.
- Memory entries: title, free-text description, typed field data, tags, a primary date, file attachments, full-text search and structured filters, aggregation (count / sum / avg / min / max, grouped).
- MCP server (Streamable HTTP at `/mcp`, bearer token) exposing tools to discover collections and types, write, search, update, delete, attach files, aggregate, and read or create dashboards.
- Small JSON REST API (`/api/v1`) with the same token auth for non-MCP clients (scripts, shortcuts).
- Dashboards: named, per-collection boards composed of views (list, table, metric, breakdown), each with saved filters, plus a dashboard-wide filter bar. A starter "Overview" dashboard is seeded for new collections.
- Web app: public landing page; authenticated app for browsing/adding/editing entries, managing types, dashboards, members/invites and API tokens (with copy-paste MCP setup snippets).
- OSS packaging: MIT license, README quick start, `.env.example`, CI that tests and publishes a container image.

## Capabilities

### New Capabilities
- `identity-auth`: user accounts, password login, browser sessions, API tokens and the caller identity attached to every request.
- `collections`: personal and shared collections, membership roles, invitations and per-collection settings.
- `entry-types`: customizable entry types with typed field definitions, defaults, and validation rules.
- `memory-entries`: creating, reading, updating, deleting, searching, filtering and aggregating memory entries, with attribution.
- `entry-attachments`: files attached to entries: upload, download, limits and access control.
- `agent-mcp`: the MCP tool contract agents use to read and write the collective memory.
- `rest-api`: the JSON HTTP API for non-MCP clients.
- `dashboards`: dashboards, views, saved filters and their computed results.
- `web-app`: the landing page and the authenticated web dashboard.
- `deployment`: container image, configuration, migrations, health checks and Dokploy/Compose installation.

### Modified Capabilities
- None (greenfield project).

## Impact

- New repository layout: `cmd/memi`, `internal/*`, `migrations` (embedded), `web` templates/static (embedded), `Dockerfile`, `docker-compose.yml`, `.github/workflows`.
- New dependencies: `github.com/jackc/pgx/v5`, `github.com/modelcontextprotocol/go-sdk`, `golang.org/x/crypto`.
- Runtime: PostgreSQL 17 (any 15+ works), one persistent volume for the database. Attachments are stored in PostgreSQL so a single database backup captures everything.
