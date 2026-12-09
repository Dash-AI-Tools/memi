# Design

## Context

See `proposal.md` for motivation. Observed owners and invariants:

- `docker-compose.yml` already runs `memi` and `db`, waits for `pg_isready`, and persists PostgreSQL 17 in `memi-db:/var/lib/postgresql/data`. The production file publishes no host ports; the local override binds the app to `127.0.0.1:8080`.
- `Dockerfile` already builds a static Go binary for a non-root distroless runtime with embedded web assets and migrations. Its health check calls `memi healthcheck`; `/healthz` pings the configured database.
- `cmd/memi/main.go` connects via `DATABASE_URL` and applies SQL migrations before serving. `internal/db/migrate.go` serializes migrators with an advisory lock and commits each file and its history row together. Existing shipped migrations must remain unchanged.
- `0001_init.sql` and `0002_annotations_assignees.sql` hold all durable state, including credentials, sessions, invites, memberships, JSONB definitions, generated search vectors, attachment bytes, annotations and assignments. PostgreSQL is already the sole persistence system; no application data conversion is needed.
- `Makefile` and `.github/workflows/ci.yml` use PostgreSQL 17. `make test-db` currently reuses any container named `memi-test-pg` without checking its major version. Integration tests create isolated databases and skip if `MEMI_TEST_DATABASE_URL` is unset.
- Only annotation and assignment specs have been synced. The completed, unarchived `bootstrap-memi` change contains the existing `deployment` contract. This change adds the separate `database-lifecycle` capability and does not edit or archive that earlier change.

Verified upstream on 2026-12-08: [PostgreSQL versioning](https://www.postgresql.org/support/versioning/) lists PostgreSQL 19.0 as released on November 19, 2026; [Docker Hub tag metadata](https://hub.docker.com/v2/repositories/library/postgres/tags/19-alpine) lists `19-alpine` for linux/amd64 and linux/arm64. The [official image documentation](https://github.com/docker-library/docs/blob/master/postgres/README.md#pgdata) specifies `/var/lib/postgresql/19/docker` as PGDATA and `/var/lib/postgresql` as the volume mount for 19. Reconfirm availability during implementation; do not silently substitute another major version.

## Goals / Non-Goals

**Goals:** retain current database and container ownership, make the supported major version consistent, and prove both clean installation and preservation of a real PostgreSQL 17 fixture through upgrade and rollback.

**Non-Goals:** a second database adapter, a migration framework, application schema redesign, a generic upgrade orchestrator, dual writers or a live production migration. This design uses a short maintenance window; no zero-downtime guarantee is made.

## Decisions

### Reuse the container stack and database code

Keep the existing application Dockerfile, health-check command, service names, configuration and pgx dependency. Verify the current image build and runtime rather than adding a second containerization path. Change container build files only for a reproduced problem. Run the existing full suite on 19, including migration rerun/concurrency checks and web, REST and MCP integration tests. No new SQL migration is justified by changing the database engine version alone.

Use the existing `postgres:MAJOR-alpine` policy with major 19 across Compose, CI and Makefile. Floating within major 19 matches current maintenance practice; fixed digests and a general version configuration layer are outside this change. Contributor startup checks the actual server major of an existing `memi-test-pg` and fails with explicit replacement instructions on mismatch; never automatically delete that container. Bound the readiness wait and report container logs on failure.

### Keep source and destination volumes separate

Use `memi-db-pg19` at `/var/lib/postgresql` for the new cluster and retain the old `memi-db` volume. Let the image own its version-specific PGDATA default. Do not mount 17 data into the 19 cluster path or rename a 17 data directory to simulate an upgrade.

To prevent unattended redeploy from exposing an empty installation, keep the legacy volume mounted read-only at `/legacy-data` on `db`. A small Compose startup shell guard checks for `/legacy-data/PG_VERSION`: if present, require an acknowledgement file at `/var/lib/postgresql/.memi-pg17-restore-verified` before invoking the official image entrypoint with `postgres`. Emit a clear upgrade-document link and exit non-zero otherwise. Keep the guard inline in Compose; it needs no app code, extra service or custom database image. The legacy mount is empty on a fresh install, which starts normally. Retain the guard and old volume after migration; removing retained storage is an explicit later operator action.

The acknowledgement records operator verification, not an automatic integrity assertion. The documented restore uses an isolated one-off PostgreSQL 19 container with only the destination volume mounted, keeping the application stopped and avoiding the normal-start guard. Create the acknowledgement only after all restore checks pass. A failed attempt uses a new destination or explicitly resets only the disposable destination before retrying; never merge a retry into a partially restored cluster.

Alternatives: a tag-only update cannot read 17 data; a fresh volume without a guard hides legacy data; `pg_upgrade` needs both server binaries and more coupled tooling. Logical backup/restore fits Memi's single-database, household-scale deployment and preserves the old cluster independently.

### Use PostgreSQL tools and one focused rehearsal

Document `pg_dump -Fc` from the stopped-writer PostgreSQL 17 installation and PostgreSQL 19 `pg_restore --exit-on-error --single-transaction --no-owner --no-acl` into an empty destination database owned by `memi`. Use containerized clients; no host PostgreSQL installation is needed. Backups contain credentials and files: create them with restrictive permissions and keep them outside the Git checkout. Record server versions, locale/encoding, original Compose project name, actual volume name and prior app/Compose revision before starting. Custom roles/extensions outside the bundled stack require their own inventory and restoration before cutover.

Add one isolated rehearsal script under `scripts/`, called by CI, using uniquely named disposable containers/volumes and never discovering or touching a live installation. Seed a PostgreSQL 17 fixture with both existing migrations and representative data in every table, then run the same restore sequence. Compare stable, ordered values of all persisted columns and every table's row count before application startup; separately validate generated search behavior. Compare attachment contents by digest and preserve migration versions/timestamps. Exercise saved login, session and token credentials, annotations, assignments and a read/write through each app adapter. Credentials/last-used timestamps can legitimately change during smoke tests, so compare the restore snapshot first.

Retain the original 17 fixture for a rollback check with the previous app artifact. Collect diagnostics before cleaning only rehearsal-owned resources. Use existing tests for behavioral coverage rather than duplicating them in the shell script; the script owns cross-version restoration and container persistence evidence.

## Risks / Trade-offs

- [Maintenance downtime] → Estimate dump/restore duration from rehearsal, stop all writers and disable Dokploy auto-deploy for the migration window.
- [Disk exhaustion] → Require capacity for both clusters and the protected dump before migration; retain source data on any failure.
- [Partial restore or premature startup] → Transactional restore with explicit failure handling, stopped application and startup acknowledgement only after verification.
- [Wrong Compose project or custom volume name] → Record resolved volume names under the old deployment and use the same project identity; verify the legacy guard points at the real source volume before redeploy.
- [Collation or generated-search differences] → Capture source locale/encoding, compare persisted state, test representative Unicode search/filter/aggregation, and reject cutover on differences requiring investigation.
- [Rollback after new writes] → The retained 17 volume is a pre-cutover snapshot. Stop writes again and require reconciliation or explicit acceptance of the data gap; never claim downgrade restores are supported.
- [Older external database users] → This changes the bundled/tested baseline, not application protocol validation. No arbitrary server-version rejection is added to `DATABASE_URL` connections; external installations manage their own upgrade and backup.

## Migration Plan

1. Before deployment, publish the upgrade runbook and rehearse it against the populated 17 fixture. Disable automatic redeploy for existing installations during the change.
2. Record the old deployment revision, image, project/volume identity, database version and locale; confirm backup destination and available disk. Stop every Memi instance and any direct database writer, leaving PostgreSQL 17 running for the final dump.
3. Produce the protected final custom-format dump. Stop PostgreSQL 17 cleanly and retain its volume untouched. Retain a local copy of the previous Compose file so rollback does not depend on reconstructing it from the new configuration.
4. Start an isolated PostgreSQL 19 container on the fresh destination volume, restore before running the app, and compare source/destination data and migration history. On failure, withhold acknowledgement, stop the destination and restart the original deployment.
5. Run the new app against the isolated restored cluster with public access still closed; verify health, credentials, entry reads/writes and attachment downloads. Write the acknowledgement after checks succeed, then stop the isolated containers cleanly.
6. Start the normal PostgreSQL 19 Compose stack using that same destination volume and project identity. Confirm version 19, app non-root execution, database readiness, automatic migration idempotency, app health and the local/Dokploy routing boundary. Recreate containers and repeat data/attachment reads to prove persistence.
7. Reopen access only after checks pass. Schedule PostgreSQL 19 backups and verify one restore. Keep the source volume and previous deployment for the operator's retention period; never include `docker compose down -v` or automatic legacy-volume deletion in the upgrade path.

Rollback before reopening access: stop the new app/cluster, restore the saved previous app and Compose revision, and start PostgreSQL 17 with its original volume. Confirm health and original fixture data. After writes resume on 19, stop writers and resolve the new-write gap before taking this path. No live migration or rollback is executed by this proposal.
