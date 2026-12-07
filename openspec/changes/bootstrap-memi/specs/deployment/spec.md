# Spec Delta

## Purpose
Make Memi trivial to self-host: one container image plus PostgreSQL, configured by environment variables, deployable with Docker Compose locally or on a Dokploy instance.

## ADDED Requirements

### Requirement: Configuration by environment
The service SHALL be configured with environment variables:
- `DATABASE_URL` (required): PostgreSQL connection string.
- `MEMI_BASE_URL` (default `http://localhost:8080`): public URL used in links, MCP snippets and to decide whether cookies are Secure.
- `MEMI_ADDR` (default `:8080`): listen address.
- `MEMI_ALLOW_SIGNUP` (default `true`): whether anyone may register without an invite.
- `MEMI_MAX_UPLOAD_MB` (default `10`).
- `MEMI_DEFAULT_TIMEZONE` (default `UTC`) and `MEMI_DEFAULT_CURRENCY` (default `USD`) for new collections.
- `MEMI_LOG_LEVEL` (default `info`).
- `MEMI_TRUST_PROXY` (default `true`): use the first `X-Forwarded-For` address as the client address (for login throttling and logs).
Invalid values SHALL stop startup with a clear message naming the variable.

#### Scenario: Missing database URL
- **WHEN** the service starts without `DATABASE_URL`
- **THEN** it exits non-zero with an error naming `DATABASE_URL`

### Requirement: Automatic migrations
On startup the service SHALL apply pending database migrations in order inside transactions, guarded so that concurrent instances do not apply them twice, and SHALL refuse to start if a migration fails. A `memi migrate` command SHALL apply migrations and exit.

#### Scenario: Fresh database
- **WHEN** the service starts against an empty database
- **THEN** all migrations are applied and the service begins serving

### Requirement: Container image
The project SHALL provide a multi-stage Dockerfile producing a small image that runs the single `memi` binary as a non-root user, listens on port 8080, includes the web assets and migrations, and defines a health check using the binary itself (`memi healthcheck`). `GET /healthz` SHALL return 200 when the database is reachable and 503 otherwise.

#### Scenario: Health check
- **WHEN** the database becomes unreachable
- **THEN** `/healthz` returns 503 and the container is reported unhealthy

### Requirement: Compose and Dokploy installation
The repository SHALL include a `docker-compose.yml` that runs Memi and PostgreSQL with a persistent named volume, waits for the database to be healthy, reads secrets from environment variables (with a `.env.example`), and does not bind host ports (so Dokploy's domain routing works). A `docker-compose.override.yml` SHALL publish port 8080 for local `docker compose up`. Documentation SHALL describe deploying to Dokploy (Compose service from the Git repo, environment, domain on service `memi` port 8080, backups) and running locally.

#### Scenario: Local quick start
- **WHEN** a user copies `.env.example` to `.env`, sets a database password and runs `docker compose up -d`
- **THEN** Memi is reachable at `http://localhost:8080` and the first user can sign up

#### Scenario: Dokploy deploy
- **WHEN** an operator creates a Compose service in Dokploy from the repository, sets the environment variables and adds a domain for service `memi` on port 8080
- **THEN** Memi is served on that domain over HTTPS with data persisted across redeploys

### Requirement: Open-source project hygiene
The repository SHALL include an MIT license, a README with features, quick start, MCP client setup, configuration reference and development instructions, and a CI workflow that runs tests against PostgreSQL and publishes a multi-architecture (amd64, arm64) image to the GitHub Container Registry on tags and the main branch.

#### Scenario: Contributor runs tests
- **WHEN** a contributor follows the README development section
- **THEN** they can start a test database and run the full test suite with one documented command
