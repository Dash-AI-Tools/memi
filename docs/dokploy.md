# Deploy Memi on Dokploy

This guide deploys Memi (the app plus its PostgreSQL database) on a [Dokploy](https://dokploy.com) instance using the `docker-compose.yml` in this repository. You need a domain whose DNS points at your Dokploy server.

## 1. Create the service

1. In Dokploy, create a Project (for example "Memi").
2. Inside the project, create a service of type Compose.
3. Open the service's General tab, choose the Git provider, and set:
   - Repository URL: `https://github.com/Dash-AI-Tools/memi.git`
   - Branch: `main`
   - Compose path: `./docker-compose.yml`
4. Save.

Dokploy will build the Memi image from the repository's `Dockerfile` on each deploy.

## 2. Environment

Open the Environment tab and add:

```
POSTGRES_PASSWORD=<a long random value>
MEMI_BASE_URL=https://memi.yourdomain.com
MEMI_ALLOW_SIGNUP=true
MEMI_DEFAULT_TIMEZONE=Europe/Madrid
MEMI_DEFAULT_CURRENCY=EUR
```

Generate the password with `openssl rand -hex 24`. Set the timezone and currency to what your household uses; they are the defaults for new collections and drive "today" and "this month". `MEMI_BASE_URL` must be the exact public URL, with `https://`, so that links, MCP snippets and secure cookies are correct.

All other variables are optional and listed in the README configuration table. Keep `MEMI_TRUST_PROXY=true` (the default) because Dokploy's Traefik sits in front of Memi.

Choose a password you will not need to change later. PostgreSQL only reads `POSTGRES_PASSWORD` when it first initializes the data volume; changing it afterwards does not change the database user's password.

## 3. Domain

Open the Domains tab and add a domain:

- Host: `memi.yourdomain.com`
- Service name: `memi`
- Port: `8080`
- HTTPS: on, certificate provider Let's Encrypt

The compose file deliberately does not publish host ports; Dokploy routes the domain to the `memi` service on its internal port 8080.

## 4. Deploy and verify

1. Click Deploy and watch the logs until the build finishes and both services start.
2. Check health: `curl https://memi.yourdomain.com/healthz` should return `200`. It returns `503` when the database is unreachable.
3. Open `https://memi.yourdomain.com`, sign up (the first account), and create a token on the Tokens page.
4. Connect an agent, for example:
   ```bash
   claude mcp add --transport http memi https://memi.yourdomain.com/mcp \
     --header "Authorization: Bearer memi_..."
   ```
5. When everyone who needs an account has one, set `MEMI_ALLOW_SIGNUP=false` in the Environment tab and redeploy. People can still join shared collections through invite links.

## Optional: image storage in SeaweedFS

By default every attachment is stored in PostgreSQL. To keep image bytes out of the database, point Memi at a private bucket on a [SeaweedFS](https://github.com/seaweedfs/seaweedfs) S3 gateway. New raster images (PNG, JPEG, GIF, WebP, ...) uploaded from the web app, the REST API or MCP `attach_file` then go to the bucket. PDFs, SVGs and other files, and every attachment that already exists, stay in PostgreSQL. Memi keeps the entry link, the metadata and the permission checks: images are still served only through Memi's own `/files/<id>` URLs, and the bucket, its address and its keys are never shown to users or agents.

1. **Lock SeaweedFS down first.** Memi only needs the S3 gateway (port `8333`). The filer (`8888`) and master (`9333`) have no authentication by default: anyone who can reach them can read and overwrite every file, bypassing Memi. Remove any public domains for the filer and master, and give the S3 gateway a public domain only if Memi cannot reach it internally, then always with HTTPS.
2. **Create the bucket and a key for Memi.** In a shell on the SeaweedFS container (`weed shell`):

   ```
   s3.bucket.create -name memi
   s3.configure -user memi -access_key <access key> -secret_key <secret key> -buckets memi -actions Read,Write,List -apply
   ```

   Generate both keys with `openssl rand -hex 20`. With identities configured, anonymous requests to the gateway are refused.
3. **Set Memi's environment** and redeploy:

   ```
   MEMI_S3_ENDPOINT=http://<seaweedfs-s3-host>:8333
   MEMI_S3_BUCKET=memi
   MEMI_S3_ACCESS_KEY=<access key>
   MEMI_S3_SECRET_KEY=<secret key>
   ```

   Use an address Memi's container reaches over the internal Docker network (for example both stacks attached to `dokploy-network` and the SeaweedFS service name as host). Set all four variables or none; a partial set stops startup with a message naming what is missing. `MEMI_S3_REGION` defaults to `us-east-1`.
4. **Check the logs.** On startup Memi logs `attachment storage: images in S3 bucket` (or `PostgreSQL`). If the bucket cannot be reached it logs a warning and starts anyway.

While SeaweedFS is down, new image uploads fail with "file storage is temporarily unavailable" (HTTP 503) instead of falling back to PostgreSQL, and stored images return 503 until it is back. Everything else keeps working. Deleting an entry, an attachment or a collection always succeeds at once; the matching objects are queued and removed from the bucket in the background, retrying until SeaweedFS answers.

To turn the feature off, unset the variables and redeploy: new images go to PostgreSQL again. Images already in the bucket still need it to be downloaded and cleaned up, so keep SeaweedFS running (and the variables set) until those entries are deleted. Memi logs a warning with their count when they exist but storage is off.

Rollback: once images are stored in SeaweedFS, do not roll Memi back to a version without this feature. Older versions see those attachments as empty files.

## Backups

PostgreSQL 19 stores its cluster at `/var/lib/postgresql/19/docker` inside the volume mounted at `/var/lib/postgresql`. The retained legacy `memi-db` volume is a rollback snapshot, not the current backup source.

Everything Memi stores is in PostgreSQL, in the named volume `memi-db-pg19`, except image bytes when [SeaweedFS storage](#optional-image-storage-in-seaweedfs) is enabled. In that case back up the SeaweedFS bucket on the same schedule as the database and restore both together: a database restored without its objects lists the images, but downloading them returns "not found".

Option A: volume backups. In Dokploy, configure a backup for the `memi-db-pg19` volume (Volume Backups) with a schedule and an S3-compatible destination.

Option B: scheduled `pg_dump`. Run this on the Dokploy host (for example from a cron job or a Dokploy scheduled job), adjusting the container name, which you can find with `docker ps | grep db`:

```bash
umask 077
docker exec <memi-db-container> pg_dump -U memi -d memi -Fc > memi-$(date +%F).dump
```

Restore into an empty database (stop the `memi` service first so nothing is writing):

```bash
docker exec -i <memi-db-container> pg_restore -U memi -d memi --exit-on-error --single-transaction --no-owner --no-acl < memi-2026-12-07.dump
```

Then start the `memi` service again. Test a restore at least once before you rely on a backup.

## Updating

**Upgrading from PostgreSQL 17:** disable auto deploy and follow [the PostgreSQL upgrade guide](postgres-upgrade.md) before redeploying this revision. A major-version upgrade needs a verified dump/restore into the new volume; changing the image tag is insufficient. The legacy volume remains read-only and normal startup is blocked until verification is acknowledged.

Click Redeploy (or enable auto deploy on pushes). Dokploy pulls the latest `main`, rebuilds, and restarts the services. Database migrations run automatically when Memi starts, and your data persists in `memi-db-pg19`. To pin a version, set the branch to a release tag instead of `main`. Back up before major upgrades.

## Using the prebuilt image

CI publishes multi-architecture images to `ghcr.io/dash-ai-tools/memi` (tags `latest` for releases, plus version and branch tags). To use one, set in the Environment tab:

```
MEMI_IMAGE=ghcr.io/dash-ai-tools/memi:latest
```

Note that `docker-compose.yml` still contains `build: .` for the `memi` service. With Dokploy building from the repository, building from source is the default path and `MEMI_IMAGE` mostly just names the image it builds. To make Dokploy pull the prebuilt image instead of building, use a copy of the compose file without the `build: .` line (for example by pasting it into Dokploy's Raw compose source).

## Troubleshooting

- 404 or bad gateway on the domain: in the Domains tab the service name must be `memi` and the port `8080`. The domain must point at the `memi` service, not `db`.
- Do not bind host ports. Do not add `ports:` to the `memi` service on Dokploy; Traefik routes to it internally, and a host binding can conflict with other apps.
- `docker-compose.override.yml` publishes port 8080 for local use. Dokploy deploys with an explicit `-f docker-compose.yml`, so the override is not applied. If your setup does apply it (you see port 8080 bound on the host), delete `docker-compose.override.yml` from your deployment.
- The `memi` container shows unhealthy: the image's health check runs `memi healthcheck`, which calls `/healthz` on `127.0.0.1:8080`. It fails when the database is unreachable or the app did not start. Read the `memi` service logs for the reason, usually a wrong `DATABASE_URL`, an invalid environment variable (the message names it) or a failed migration.
- `POSTGRES_PASSWORD` error on deploy: the compose file refuses to start without it. Add it in the Environment tab.
- Password authentication fails after you changed `POSTGRES_PASSWORD`: the database volume was initialized with the old password. Restore the old value, or change the password inside PostgreSQL with `ALTER USER memi PASSWORD '...'`.
- Login works but you are signed out immediately, or cookies are rejected: check that `MEMI_BASE_URL` matches the URL you use in the browser, including `https://`.
- Increase log detail by setting `MEMI_LOG_LEVEL=debug` and redeploying.
