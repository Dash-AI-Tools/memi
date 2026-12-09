# Verification

Implemented and verified on 2026-12-08 using Docker's local Kiri engine (linux/arm64), PostgreSQL 19.0 and Go 1.27.4. Application runtime code, dependencies, Dockerfile and shipped SQL migrations were unchanged.

- `go vet ./...` passed.
- `MEMI_TEST_DATABASE_URL=postgres://memi:memi@localhost:55433/memi?sslmode=disable go test -race -timeout 300s -json ./...` passed: 139 tests across eight test-bearing packages. No test was skipped; `internal/testdb` has no test files. A dedicated disposable PostgreSQL 19 database was used because the existing contributor container was PostgreSQL 17.
- `shellcheck scripts/test-db.sh scripts/test-postgres-upgrade.sh` and shell syntax checks passed.
- `./scripts/test-postgres-upgrade.sh` passed in full. It checked fresh Compose install, non-root runtime, embedded CSS, recreation of both containers with preserved data, database outage/health failure/recovery, blocked legacy startup, populated 17-to-19 dump/restore, transactional rejection of a truncated dump, exact snapshots of every table and attachment digests, intentional corruption detection, saved credentials/session/token access, web/REST/MCP reads and writes, verified startup, and rollback to the untouched 17 source using the tracked baseline app.
- The same rehearsal tested the production-only Compose file with no published ports and reached `http://memi:8080/healthz` from the database container on its private network, matching the service routing required by Dokploy.
- The rehearsal exercised contributor database fresh creation, running reuse and stopped reuse on 19, retained sentinel data across reuse, and rejected a stopped 17 container while preserving both its data and stopped state.
- `docker buildx build --platform linux/amd64,linux/arm64 --output type=oci,dest=/tmp/memi-pg19-multiarch.tar .` passed. The OCI index includes linux/amd64 and linux/arm64 images. The existing image-publishing workflow retains both targets and now depends on the PostgreSQL 19 suite and upgrade rehearsal.
- `openspec validate migrate-postgres-19-container-stack --strict` and `git diff --check` passed.

The initial rehearsal and suite used only disposable databases; they did not migrate or delete the existing PostgreSQL 17 volumes. No hosted Dokploy deployment, GitHub Actions run or registry publication was triggered; those integrations were checked locally through their Compose/buildx configuration and service routing.

## Local installation cutover

On 2026-12-08, the user authorized upgrading and running the existing local installation:

- Saved the original container configuration, Compose files, credentials, app image (`memi:pre-pg19`), final database dump and protected row snapshots in `~/memi-pg19-backup-20261208-211643`. Retained the original `memi_memi-db` volume read-only.
- Restored PostgreSQL 17.12 into PostgreSQL 19.0 using the separate `memi_memi-db-pg19` volume. Encoding and locale matched; every original table row, attachment digest and migration record matched before app startup.
- Started the current app in isolation, verified health/login/CSS, and confirmed the pending `0002_annotations_assignees` migration applied without changing existing data. Cut over the `memi` Compose project to port 8080.
- Recreated both containers and compared the complete database snapshot again: all data matched. Both services were healthy; health, login and embedded CSS returned HTTP 200. The retained installation contains 9 users, 14 collections and 9 entries.
- Retained the stopped contributor container as `memi-test-pg17-retained-20261208`, created its PostgreSQL 19 replacement with `make test-db`, and passed `make test` (including the database integration packages) and `go vet ./...`.
- The standard Docker build could not resolve registry images in this session. Built the current source with the local Go toolchain (`CGO_ENABLED=0 GOOS=linux GOARCH=arm64`, matching the Dockerfile flags), then packaged it with the existing Dockerfile runtime stage and cached distroless image using `DOCKER_BUILDKIT=0`. The repository Dockerfile was unchanged.
- Added `.env` to `.gitignore` before retaining the original local credentials there. Corrected the upgrade guide's locale inventory query to read `pg_database`, since this server rejected `SHOW lc_collate`.
