# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Memi serves two distinct audiences, and design treats them separately:

- **The installer.** One technical person who self-hosts Memi (Docker Compose or Dokploy), creates collections, issues API tokens and connects AI agents (Claude Code, Claude Desktop, Cursor, Grok, any Streamable HTTP MCP client). The landing page, README, setup docs and token pages speak to this person.
- **The household member.** Someone who uses Memi only through the web dashboard and may never touch an agent, a token or a terminal, for example the installer's partner. The signed-in app (feed, entries, dashboards, invites) must work for this person without technical knowledge.

The founding use case is a couple managing their household together: appointments, reminders, expenses, debts between them, shared goals. Memi also works for one person alone, or for any group sharing collections.

## Product Purpose

AI agents forget everything between sessions, and each agent keeps its own silo. Memi gives every agent and every person a user shares with one place to remember things. Agents write and query it over MCP; people read and edit it in the web app. Success means a household stops repeating facts to each agent and can answer "what did we spend on groceries this month?" or "when is the dentist?" from any agent or from the dashboard.

## Positioning

A self-hosted, open-source collective memory that is shared across agents *and* people, with attribution on every entry ("by Luis via Claude Code"). It runs on the user's own server and database: one Go binary plus PostgreSQL, with attachments stored in the database so one backup covers everything. Memi is a standalone open-source project with its own identity; Dash AI Tools is only the GitHub organization that hosts it. No hosted version exists or is promised.

## Operating Context

- Agents connect to `/mcp` with a personal bearer token (read or read/write scope); scripts and phone shortcuts use the REST API at `/api/v1`.
- Every user has a private personal collection. Shared collections (for example "Casa") have owner, editor and viewer roles and are joined through single-use invite links that expire after 7 days. No email is sent; the owner shares the link by hand.
- Typical moments: an agent saving a receipt or reminder mid-conversation; a person checking the monthly spend or the upcoming week on the dashboard; the owner inviting a partner and setting up types.
- Money and dates use each collection's currency and timezone (the founding household uses COP).

## Capabilities and Constraints

- Entry types are customizable per collection. Built in: note, event, reminder, task, goal, expense, debt. Custom types carry typed fields (text, number, money, date, datetime, boolean, select, multiselect, person, url), plus body text, tags and file attachments (up to 10 MB each).
- Dashboards hold list, table, metric and breakdown views with saved filters and a dashboard-wide filter bar. New collections get a starter "Overview" dashboard.
- Search is PostgreSQL full-text (language-neutral, no stemming) plus structured filters and aggregation.
- The web app is server-rendered Go `html/template` with embedded static assets: no JavaScript build step, no CDN, a strict Content Security Policy, and it works without JavaScript.
- Not in v1: OAuth for MCP clients, password reset by email, reminder notifications, vector search, a hosted offering.

## Brand Commitments

- Name: **Memi**. An existing logo lives at `internal/web/static/logo.svg`.
- Own identity, separate from the Dash AI Tools brand.
- MIT licensed; copyright "Dash AI Tools and Memi contributors".

## Evidence on Hand

- A working product with an end-to-end household scenario (`scripts/e2e-household.sh`) and seeded defaults (seven types, the Overview dashboard).
- No screenshots yet (the README has a placeholder for `docs/screenshot.png`), no users, testimonials, adoption numbers, benchmarks or press. Future work must not invent any of these.

## Product Principles

1. **One memory, many writers.** Every surface reinforces that agents and people share the same facts, and shows who wrote what and through which agent.
2. **The non-technical member is a first-class user.** Nothing in the signed-in app requires understanding tokens, MCP or self-hosting.
3. **Yours, on your server.** Privacy and ownership are the product, not a feature: no third-party calls, no tracking, one database to back up.
4. **Small and easy to run.** Prefer the simple, dependency-light option; installation must stay a few commands.

## Accessibility & Inclusion

- The interface must support **English and Spanish**. Today it is English only; new and changed UI must keep copy translatable (no text baked into images, layouts that tolerate longer Spanish strings, locale-aware dates and money).
- Entries may be written in any language.
- Core flows must keep working without JavaScript.
