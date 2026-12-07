# Verification notes (2026-12-07)

## Automated checks
- `gofmt -l .` empty, `go vet ./...` clean.
- `go test -race -count=1 ./...` against PostgreSQL 17: 125 tests passing across 9 packages
  (core integration, server, MCP over the real SDK client, REST, web httptest flows, review regressions).
- `openspec validate bootstrap-memi --strict`: valid.
- `actionlint .github/workflows/ci.yml`: clean.

## README quick start (task 6.1 / 6.3)
Fresh `git clone` → `cp .env.example .env` → set `POSTGRES_PASSWORD` → `docker compose up -d`:
both containers healthy, `GET /` 200, `GET /healthz` → `ok`.

## End-to-end household scenario (task 7.1)
`scripts/e2e-household.sh` against the composed stack:
- Ana signs up, creates "Casa" (America/Bogota, COP), creates an editor invite; Luis signs up through it and sees Casa.
- Each creates a write token with Casa as default collection ("Claude Code", "Grok on phone").
- MCP (stateless streamable HTTP, bearer token): `initialize`, `tools/list` (14 tools), `whoami`,
  `remember` expense ×2 (numeric string coerced, `paid_by: "me"` resolved), `remember` reminder with offset-less datetime
  interpreted in collection tz, unknown type returns `isError` listing valid keys.
- `aggregate` sum of amount by category this month → total 227,400 COP, groceries 182,400 / health 45,000.
- `search` upcoming reminders from Luis's token returns the reminder with author and token name.
- REST `GET /api/v1/entries?type=expense` shows attribution (`Luis via Grok on phone`, `Ana via Claude Code`); no token → 401.
- Web: Overview renders all six starter views, "Coming up" contains the reminder, feed shows "via <token>" attribution.

## Browser review (Chrome)
Landing page, login, Overview dashboard, feed and entry form checked visually. Two CSS bugs found and fixed:
breakdown bars had no visible fill (inline span ignored width), and the "New entry" button was invisible
(menu summary rule overrode `.btn-primary`).

## Independent review
Security/correctness review found no authorization or data-isolation holes; fixed 7 lower-severity bugs with regression
tests (NUL bytes → 500, stale primary date after clearing date field, date-only entries after timezone change, login timing
oracle, unbounded throttle keys, invite codes in logs, broken curl snippet). Client IP for throttling now uses the
proxy-appended (last) `X-Forwarded-For` entry.

## Known limitations (documented, accepted for v1)
- Login throttling is in-memory (single instance).
- No `ReadTimeout` on the server (MCP streaming); header timeout only.
- Not covered: OAuth for MCP clients, email delivery/password reset, notifications, vector search.
