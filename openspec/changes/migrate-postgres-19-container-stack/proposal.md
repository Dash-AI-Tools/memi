# Proposal

## Why

Memi already ships as a non-root application container with a PostgreSQL 17 Compose service. Move the supported container stack to PostgreSQL 19 while giving existing installations a tested upgrade path that preserves their data and a usable rollback point.

## What Changes

- Make `postgres:19-alpine` the database baseline for Compose, CI and contributor test databases.
- **BREAKING**: use a new PostgreSQL 19 named volume mounted at `/var/lib/postgresql`, replacing the PostgreSQL 17 layout at `/var/lib/postgresql/data`. Existing installations must follow the documented dump/restore procedure before redeploying; changing the image tag alone is not an upgrade.
- Provide an operator-run, maintenance-window upgrade procedure: stop writers, back up PostgreSQL 17, restore into a fresh PostgreSQL 19 volume, verify preservation, then resume service. Preserve the original volume for rollback.
- Guard normal database startup when legacy data is present until the operator acknowledges a verified restore, preventing an unattended redeploy from presenting an empty installation.
- Reuse the existing Dockerfile, embedded assets, health checks, Compose service names, local override and Dokploy routing; prove the whole application stack works and retains data after container recreation.
- Align deployment, backup and contributor documentation with PostgreSQL 19, including safe handling of existing PostgreSQL 17 test containers.

## Capabilities

### New Capabilities

- `database-lifecycle`: the supported database major version, persistent storage layout, verified major-version upgrades and rollback. This complements the container and installation requirements in the completed but unarchived `bootstrap-memi/specs/deployment` artifact.

### Modified Capabilities

None. The synced annotation and assignment capabilities and the existing deployment contract retain their behavior.

## Impact

- Implementation areas: `docker-compose.yml`, `Makefile`, `.github/workflows/ci.yml`, deployment documentation, and a focused upgrade rehearsal/check script under `scripts/`. Adjust `Dockerfile` or `.dockerignore` only if container verification finds a concrete issue.
- Reuse `pgx/v5`, `DATABASE_URL`, `internal/db` and the existing SQL migrations. No application schema change or new runtime dependency is planned.
- PostgreSQL 17 installations require downtime and enough disk for the original cluster, a protected backup and the new cluster. Operators must migrate before enabling the new stack; ordinary redeploys must not silently replace an existing installation with an empty database.
- Out of scope: executing a live migration, deleting old volumes, Kubernetes, managed database provisioning, zero-downtime replication, new product features and broader Go/dependency upgrades.
