# Tasks

## 1. Database container and upgrade instructions

- [x] 1.1 Update `docker-compose.yml` to `postgres:19-alpine`, add `memi-db-pg19:/var/lib/postgresql`, retain `memi-db` read-only at `/legacy-data`, and add the startup guard described in design.md. Verify `docker compose config` for both production-only and locally merged files, keeping production host ports absent and local access on `127.0.0.1:8080`.
- [x] 1.2 Add `docs/postgres-upgrade.md` with concrete commands for recording the old revision/project/volume identity, stopping writers, protected dump, isolated restore, preservation checks, acknowledgement, cutover and rollback; link it from `docs/dokploy.md` before ordinary redeploy instructions. Verify commands against disposable 17/19 containers and that they never delete the legacy volume or depend on a host PostgreSQL client.
- [x] 1.3 Add focused disposable-container checks alongside the upgrade rehearsal for fresh startup and legacy-startup refusal. Verify the guard blocks populated legacy storage without acknowledgement, permits a verified destination, leaves legacy files untouched, and handles failed/partial restores without acknowledging them.

## 2. Contributor and CI database baseline

- [x] 2.1 Update `make test-db` to create PostgreSQL 19 and check the actual major version before accepting a reused `memi-test-pg`; bound readiness waits and show actionable failure diagnostics. Verify fresh creation, repeated startup, stopped-container reuse, and refusal of an existing 17 container without deleting its data.
- [x] 2.2 Update the CI test database to PostgreSQL 19 and align `README.md`, `CONTRIBUTING.md`, `docs/architecture.md` and backup/storage references in `docs/dokploy.md`. Verify the documented `make test-db`/`make test` flow and that remaining PostgreSQL 17 references are intentional migration or historical context; leave earlier OpenSpec artifacts unchanged.
- [x] 2.3 Run `go vet ./...` and the full `go test -race -timeout 300s ./...` suite with `MEMI_TEST_DATABASE_URL` set to PostgreSQL 19. Verify database integration packages execute without environment-based skips, including repeat/concurrent migrations and annotation/assignment coverage; change runtime code only for a demonstrated compatibility failure.

## 3. Data preservation and rollback rehearsal

- [x] 3.1 Add a focused script under `scripts/` that creates isolated PostgreSQL 17/19 fixtures, applies the shipped migrations, seeds representative rows in every table, dumps and restores with transactional failure handling, and compares ordered persisted values, table counts, attachment digests and migration history before app smoke tests. Verify generated search, JSONB, Unicode, relationships, attribution and timestamps, and clean up only uniquely named rehearsal resources.
- [x] 3.2 Extend that rehearsal to exercise preserved login/session/token credentials and web, REST and MCP entry reads/writes against the restored database, including annotation and assignment reads and attachment download. Verify an intentionally invalid restore produces a failure and no migration acknowledgement; document the script command and expected outcomes in the upgrade guide.
- [x] 3.3 Prove rollback before cutover by restarting the retained 17 fixture with the previous application artifact and checking original data and health. Verify the guide distinguishes this safe rollback point from the reconciliation needed after new writes on 19, and that retry instructions never restore over a partially populated destination.
- [x] 3.4 Wire the isolated upgrade rehearsal into CI alongside the PostgreSQL 19 suite, with bounded waits and failure logs. Verify a successful 17-to-19 run and a failed preservation check yield the correct job statuses before the existing image publish job can run.

## 4. Complete container stack verification

- [x] 4.1 Build the existing application image and start the complete stack in an isolated Compose project. Verify non-root runtime, embedded assets, healthy containers and signup/login; recreate both containers and verify original entries and attachment bytes survive. Stop the database and verify `/healthz` returns 503 and the application container becomes unhealthy, then restore the database and verify recovery.
- [x] 4.2 Validate both linux/amd64 and linux/arm64 image builds through the existing buildx workflow, and exercise the production-only Compose configuration using the documented Dokploy service/port routing. Record image-build, routing, upgrade, rollback and persistence evidence; disclose any environment-limited checks instead of marking them passed.

## Workflow follow-up

- Review and archive this change after implementation and its checks pass. This proposal does not run a live database migration or delete retained storage.
