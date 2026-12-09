# Design

## Context

- `core.Service.CreateCollection` already applies validation, defaults, slugs, the owner membership, built-in types, and the Overview dashboard. The web app calls it. MCP only needs an adapter.
- `save_type` (types) and `attach_file` (base64 files) already exist in MCP. Types need no change.
- `attachments.content` is `bytea NOT NULL`. `core.AddAttachment` is the only write path, used by web, REST, and MCP. `GetAttachmentContent` returns the full `[]byte` to two download handlers: `internal/httpapi/attachments.go` and `internal/web/attachments.go`. Attachments are deleted directly or by `ON DELETE CASCADE` from entries and collections, and through collections from users.
- The target SeaweedFS deployment, as shown in Dokploy, exposes three public HTTP domains without TLS: master (`:9333`), filer (`:8888`), and the S3 gateway (`:8333`). Memi only needs the S3 gateway.
- There is no background-job runner. `memi serve` runs one HTTP server per process, and more than one replica may run.

## Goals / Non-Goals

**Goals:**

- Keep one owner for each rule: `core` decides where bytes go, and adapters stay unaware of storage.
- Avoid orphaned objects when attachments are deleted through any path, including cascades.
- Keep the SeaweedFS dependency optional and its failure modes predictable.

**Non-Goals:**

- Moving existing PostgreSQL attachments to SeaweedFS. A later backfill command can do this.
- Storing non-image files in SeaweedFS, generating thumbnails, or resizing images.
- Using the SeaweedFS filer or master APIs, presigned URLs, or direct browser access to the bucket.
- Adding new MCP tools for types or image retrieval.

## Decisions

### 1. `create_collection` is a thin MCP adapter

Register `create_collection` in `registerWriteTools` with a `createCollectionIn{name, description, timezone, currency}` input. It calls `svc.CreateCollection` and returns the existing `collectionOut` view with role `owner`. Core already rejects read-scope tokens and returns field-level validation errors. Add the tool to the server instructions ("create_collection when no existing collection fits, then save_type for its types") and to `docs/mcp.md`, including the read-only tool list.

*Alternative:* add an option to make the new collection the token's default. This is not part of the request, and the spec requires the current default to stay unchanged.

### 2. Use the S3 gateway through `minio-go`

Memi uses the SeaweedFS S3 API with an access key and secret key, a private bucket, and path-style addressing. `github.com/minio/minio-go/v7` is a single focused module that supports path-style requests to custom endpoints and handles SigV4 signing, retries, and streaming.

*Alternatives:*

- The filer HTTP API is simpler, but it has no authentication by default. Anyone who can reach the filer could read or write every image without Memi's permission checks.
- `aws-sdk-go-v2` works, but adds several modules for the same three calls.
- Writing SigV4 by hand avoids a dependency, but then Memi owns security-sensitive code.

### 3. Hide storage behind a small interface in `core`

```go
type objectStore interface {
    Put(ctx, key, contentType string, data []byte) error
    Get(ctx, key string) (io.ReadCloser, error)
    Delete(ctx, key string) error // a missing object is success
}
```

`internal/objectstore` provides the S3 implementation and maps transport and 5xx errors to a sentinel error. `core.Service` receives an optional store at construction. If the store is `nil`, storage is disabled and behavior stays the same as today. Tests use an in-memory fake. A separate opt-in integration test uses a real SeaweedFS when `MEMI_TEST_S3_ENDPOINT` is set.

### 4. Schema: one storage location per row

Migration `0003_attachment_object_storage.sql`:

- Change `attachments.content` to allow `NULL`.
- Add `storage_key text UNIQUE`.
- Add `CHECK ((content IS NULL) <> (storage_key IS NULL))`.
- Add `attachment_object_deletions (storage_key text PRIMARY KEY, enqueued_at, attempts int, last_error text)`.
- Add an `AFTER DELETE` row trigger on `attachments`. When `storage_key IS NOT NULL`, the trigger inserts that key into the deletion queue.

The trigger covers direct deletes and every cascade from entries, collections, and users in the same transaction. Application code cannot miss a cascade path.

Object keys are `attachments/<collection_id>/<attachment_id>`. Core generates the attachment UUID before upload so that it can build the key. A leftover object can then be matched back to a missing row by key.

### 5. Upload order: authorize and validate, put, then commit

`AddAttachment` performs these steps:

1. Authorize the request and check size, empty content, and the attachment count without holding locks.
2. Decide where to store the file. A file goes to SeaweedFS only if a store is configured and `normalizeContentType` returns an `image/*` type other than SVG.
3. Put the object.
4. Run the existing transaction: lock the entry, count attachments again, and insert the row with `storage_key`.

If the transaction fails after the object was written, insert the key into the deletion queue in a separate statement so the background worker removes it. Do not hold the entry row lock during network I/O.

A put failure returns a new `core.Unavailable` error kind: "file storage is temporarily unavailable; try again later". HTTP maps it to 503 in `httpapi` and `web`. MCP passes the message through `toolError` unchanged. Memi does not fall back to PostgreSQL. A silent fallback would grow the database without warning and make an image's storage location depend on timing.

### 6. Stream downloads

Change `GetAttachmentContent` to return `(*Attachment, io.ReadCloser, error)`. PostgreSQL rows return `io.NopCloser(bytes.NewReader(content))`, and SeaweedFS rows return the object body. Both handlers set `Content-Length` from `size_bytes` and copy the stream. Both handlers already set the same headers. Move the header logic from the two duplicate download handlers into one helper so headers stay the same for both storage backends.

### 7. A background deletion worker in `serve`

`core.Service.PurgeDeletedObjects(ctx, limit)` processes the queue in batches. It selects up to `limit` rows with `FOR UPDATE SKIP LOCKED` so replicas do not process the same row. For each row, it calls `Delete`, removes the row on success, and on failure increments `attempts` and records `last_error`. `memi serve` starts a goroutine when a store is configured. It runs every minute and also runs right after a delete through a non-blocking signal channel. The worker stops with the server context.

*Alternative:* delete inline in `DeleteAttachment` or `DeleteEntry`. That would miss collection and user cascades, and an outage would fail or slow down user deletions.

### 8. Configuration

Extend `config.Config` with `S3Endpoint`, `S3Bucket`, `S3AccessKey`, `S3SecretKey`, and `S3Region`. Use the existing validation pattern: either all four required values are set or none are. The endpoint must be an `http` or `https` URL, and TLS follows the URL scheme. At startup, `serve` logs the storage mode and runs one `BucketExists` check. If the check fails, Memi logs a warning and still starts. Startup does not depend on SeaweedFS being available.

## Risks / Trade-offs

- **[Risk] The public filer and master domains bypass Memi.** By default, they let anyone on the internet read or write every object without authentication. → **Mitigation:** in the deployment docs, tell operators to remove the public filer and master domains, keep the bucket private, and point Memi to the S3 gateway on the internal Docker or Dokploy network (`http://<seaweedfs-service>:8333`). If the S3 gateway must cross the internet, use HTTPS.
- **[Risk] Memi crashes after a put and before the commit.** The object is left orphaned. → **Mitigation:** this is rare and costs only storage. The key includes the attachment ID, so an operator can match leftover objects to missing rows. The design records this risk instead of adding a sweeper.
- **[Risk] Backups split across two systems.** `pg_dump` no longer contains newly uploaded images. → **Mitigation:** `docs/dokploy.md` and `docs/architecture.md` must say to back up the bucket together with PostgreSQL, and that rows restored without their objects return 503 or 404 on download.
- **[Risk] Rolling back to the old binary breaks SeaweedFS-backed rows.** The old code scans a `NULL` `content` value as an empty file. → **Mitigation:** do not roll back past the migration after images have been stored in SeaweedFS. If a rollback is required, first disable storage. Then either delete SeaweedFS-backed rows or copy their bytes back to PostgreSQL. The migration itself only adds columns and constraints, so existing rows stay valid.
- **[Trade-off] Uploads still buffer the whole file in memory.** The current size limit is 10 MB by default and at most 1 GB. Streaming uploads end to end is out of scope.
- **[Trade-off] Images depend on SeaweedFS uptime.** A SeaweedFS outage blocks new image uploads and image downloads. All other Memi features keep working.

## Migration Plan

1. Deploy the new version without `MEMI_S3_*`. The migration runs, and behavior stays the same.
2. Lock down SeaweedFS: create the bucket, create an S3 identity scoped to that bucket, and remove the public filer and master domains.
3. Set `MEMI_S3_*` and redeploy. New raster images go to SeaweedFS, and existing attachments stay in PostgreSQL.
4. To disable SeaweedFS later, unset the variables. New uploads go to PostgreSQL again. SeaweedFS-backed rows still need the store for downloads and cleanup, so keep the store configured until those rows are deleted or backfilled. Startup logs a warning with the count of SeaweedFS-backed rows when storage is disabled.
