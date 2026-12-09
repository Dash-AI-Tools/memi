# Spec Delta

## Purpose

Keep Memi's supported PostgreSQL runtime consistent and preserve installation data through container recreation, major-version upgrades and rollback.

## ADDED Requirements

### Requirement: PostgreSQL 19 baseline
The bundled application stack, CI integration tests and documented contributor database SHALL use PostgreSQL 19. Existing test containers on another major version SHALL produce an actionable error rather than silently run tests against the wrong version or be deleted automatically.

#### Scenario: Fresh installation
- **WHEN** an operator starts the documented Compose stack with fresh storage and valid configuration
- **THEN** PostgreSQL reports major version 19, application migrations succeed, and the application becomes healthy

#### Scenario: Existing contributor database
- **WHEN** a contributor starts the test database with an existing PostgreSQL 17 test container
- **THEN** the command fails with instructions for explicitly replacing the disposable container and leaves that container and its data intact

### Requirement: Durable container storage
The bundled PostgreSQL 19 service SHALL store its cluster in an explicitly named volume mounted at `/var/lib/postgresql`. Recreating the application and database containers SHALL preserve all application data. Production SHALL keep the database private and retain the existing local application access and Dokploy routing behavior.

#### Scenario: Container recreation
- **WHEN** an operator recreates both containers without deleting named volumes
- **THEN** existing users, collections, entries, attachments, annotations, assignments and dashboards remain available with their original identifiers and content

#### Scenario: Network boundaries
- **WHEN** the production Compose file is used without the local override
- **THEN** neither service publishes a host port and the app is available to the deployment proxy on service `memi` port 8080

### Requirement: Guard against unmigrated installations
An existing bundled PostgreSQL 17 installation SHALL NOT silently start as an empty PostgreSQL 19 installation. Normal stack startup SHALL fail with migration guidance when legacy data exists until the operator explicitly records successful restore verification. The legacy volume SHALL remain intact.

#### Scenario: Redeploy before migration
- **WHEN** an operator redeploys the PostgreSQL 19 stack with an existing legacy cluster and no verified migration acknowledgement
- **THEN** startup fails with an actionable migration message, the app does not serve an empty installation, and no legacy files are changed

### Requirement: Verified major-version upgrade
The project SHALL document and rehearse an operator-run PostgreSQL 17 to 19 logical backup and restore with writes stopped. Verification SHALL preserve all table rows, identifiers, relationships, stored credentials, attachment bytes and migration history; generated search behavior and application access SHALL remain functional. A failed restore or verification SHALL prevent cutover.

#### Scenario: Successful restore
- **WHEN** a representative populated PostgreSQL 17 installation is backed up and restored to an isolated PostgreSQL 19 cluster
- **THEN** preservation checks pass, existing login and token credentials work, and the web, REST and MCP interfaces can read and write through the restored database

#### Scenario: Incomplete restore
- **WHEN** restore fails or preservation checks differ from the source
- **THEN** the procedure reports failure, withholds the verified migration acknowledgement, and keeps production on the retained PostgreSQL 17 installation

### Requirement: Recoverable cutover
The upgrade procedure SHALL retain the original PostgreSQL 17 volume, a protected logical backup and the previous application/Compose revision. It SHALL explain rollback before writes resume and require reconciliation or explicit acceptance of lost new writes after cutover. Deleting retained data SHALL be a separate operator action.

#### Scenario: Rollback during verification
- **WHEN** the operator rejects the restored stack before reopening writes
- **THEN** the previous app and PostgreSQL 17 configuration can resume from the retained volume without losing pre-upgrade data

#### Scenario: Rollback after new writes
- **WHEN** the operator considers rollback after accepting writes on PostgreSQL 19
- **THEN** the procedure requires stopping writers and resolving the new-write data gap before reverting, and does not claim a PostgreSQL 19 dump can safely restore into PostgreSQL 17
