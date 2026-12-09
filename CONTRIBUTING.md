# Contributing to Memi

Thanks for helping. Memi is a small Go service; the aim is to keep it simple to read, run and self-host.

## Dev setup

Requirements: Go 1.26 or newer and Docker.

```bash
git clone https://github.com/Dash-AI-Tools/memi.git
cd memi
make test-db   # throwaway postgres:19-alpine on localhost:55432
make test      # go test -race ./... with MEMI_TEST_DATABASE_URL set
```

Run the server against that database:

```bash
DATABASE_URL="postgres://memi:memi@localhost:55432/memi?sslmode=disable" make run
```

Then open http://localhost:8080. Other targets: `make build`, `make fmt`, `make lint`.

## Tests

- `internal/core` tests are integration tests against a real PostgreSQL. They use `MEMI_TEST_DATABASE_URL`, create a uniquely named database per test package, migrate it and drop it afterwards. They are skipped, with a message, when the variable is unset.
- Adapters (REST, MCP, web) are tested over HTTP with `httptest` against the same database.
- New behavior needs tests; bug fixes need a test that fails without the fix.
- CI runs `gofmt`, `go vet` and `go test -race ./...` against a Postgres service. Run the same locally before pushing.

The test database command requires PostgreSQL 19 and refuses an existing older container. It never deletes that container automatically. Only if its data is disposable, run `docker rm -fv memi-test-pg` and then `make test-db`.

Run `./scripts/test-postgres-upgrade.sh` to rehearse the PostgreSQL 17 → 19 upgrade, failed-restore handling, data preservation, container persistence and rollback. It needs Docker Compose, curl and Python 3, and creates only uniquely named disposable resources. CI runs it before publishing images.

## Spec-driven workflow (OpenSpec)

Requirements live in `openspec/`. Notable behavior changes start as a change proposal there, not as code.

1. Create `openspec/changes/<change-name>/` with a `proposal.md` (why and what changes), a `design.md` when there are non-obvious decisions, `specs/<capability>/spec.md` with the requirements, and a `tasks.md` checklist.
2. Write requirements as `### Requirement:` blocks using SHALL, each with at least one `#### Scenario:` using WHEN and THEN. The scenarios are the acceptance criteria: tests should cover them.
3. Open a pull request with the proposal for discussion before or alongside the implementation.
4. Implement against the tasks, ticking them off.
5. When the change is merged, its spec deltas are synced into the main specs (the OpenSpec CLI and `/opsx:*` commands help with this).

Small fixes and documentation changes do not need a proposal. If a fix changes documented behavior, update the relevant spec.

## Code style and architecture

- Format with `gofmt` and keep `go vet ./...` clean.
- Prefer the standard library. Do not add a dependency unless it removes real complexity; mention the reason in the pull request. Current dependencies are pgx, the official MCP Go SDK and `golang.org/x/crypto`.
- `internal/core` owns the domain: validation, authorization (scope, role, membership), and all SQL. Adapters (`mcpserver`, `httpapi`, `web`) stay thin: parse input, call `core`, render the result or map `core.Error` kinds to HTTP statuses, MCP error results or form errors. Do not duplicate rules in an adapter.
- All SQL uses positional parameters. Never build queries by interpolating user values.
- Error messages should tell the caller how to fix the problem (list the valid options). Agents rely on them.
- Non-members must get "not found" rather than "forbidden" so collections do not leak.
- Database changes are new numbered files in `internal/db/migrations`, additive where possible. Never edit a migration that has shipped.
- The web UI is server-rendered with `html/template`, one stylesheet and minimal JavaScript. Keep it working without JavaScript and without external assets.

## Commits and pull requests

- Once per clone, run `make hooks`. That sets `core.hooksPath` to `.githooks`.
- The pre-push hook scans blobs in the commits being pushed and blocks a tracked `.env` (except `.env.example`), a PEM private key, an `AKIA…` access key id, and any secret-named assignment or database URL whose value looks real. Placeholders stay allowed. Your ignored local `.env` is not part of the push.
- CI runs the same check on every push and pull request. Skipping `make hooks`, or using `git push --no-verify`, does not skip GitHub.
- Keep commits focused, with a short imperative subject line (for example "Add attachment size limit to REST upload") and a body that explains why when it is not obvious.
- One logical change per pull request. Describe what changed and how you tested it, and link the OpenSpec change if there is one.
- The PR should pass CI and update docs (`README.md`, `docs/`) when behavior or configuration changes.
- Security issues: please report them privately to the maintainers through GitHub's private vulnerability reporting rather than a public issue.

## License

By contributing you agree that your contributions are licensed under the [MIT License](LICENSE).
