# Tasks

## 1. MCP collection creation

- [x] 1.1 Add `createCollectionIn` and register `create_collection` in `internal/mcpserver/tools_write.go`. It calls `svc.CreateCollection` and returns `collectionOut` with role `owner` and a one-line text response. Verify with `go build ./...`.
- [x] 1.2 Add MCP tests in `internal/mcpserver/mcpserver_test.go`. Cover: a write token creates a collection with the default timezone and currency; `list_collections` shows the new collection; `save_type` succeeds on it; the built-in types and the Overview dashboard exist; the token's default collection stays the same; a read token gets a write-scope error; blank names and invalid timezone or currency values return field errors. Verify the new tests pass with `make test`.
- [x] 1.3 Mention `create_collection` and its relation to `save_type` in the server `instructions`, and document the tool in `docs/mcp.md`, including the read-only tool list. Verify that `docs/mcp.md` lists every name passed to `addTool`.

## 2. Storage configuration and client

- [x] 2.1 Add `MEMI_S3_ENDPOINT`, `MEMI_S3_BUCKET`, `MEMI_S3_ACCESS_KEY`, `MEMI_S3_SECRET_KEY`, and `MEMI_S3_REGION` to `internal/config`. Require all four non-region values or none, check that the endpoint is an http(s) URL, and default the region to `us-east-1`. Verify with `config_test.go` cases: none set, all set, partial set (the error names each missing variable), and a bad endpoint.
- [x] 2.2 Add `github.com/minio/minio-go/v7` and create `internal/objectstore` with an S3 store that implements `Put`, `Get`, `Delete`, and `BucketExists`. Use path-style addressing and take TLS from the URL scheme. `Delete` treats a missing object as success. Transport and 5xx failures map to a sentinel unavailable error. Verify with `go build ./...`, and with an opt-in test that runs only when `MEMI_TEST_S3_ENDPOINT` is set.
- [x] 2.3 Document the variables in `.env.example` and `docker-compose.yml`. Pass them through empty by default so storage stays disabled. Verify that `docker compose config` renders the file without errors when `.env` has no `MEMI_S3_*` values.

## 3. Schema and core storage routing

- [x] 3.1 Add `internal/db/migrations/0003_attachment_object_storage.sql`. It makes `content` nullable, adds a unique `storage_key`, adds a one-store `CHECK`, creates the `attachment_object_deletions` table, and adds an `AFTER DELETE` trigger that queues `storage_key`. Verify with a `migrate_test.go` case. The case runs the migration on a database that has existing attachments and checks that the rows remain valid. It also checks that deleting an entry, a collection, and a user queues every key.
- [x] 3.2 Add the `Unavailable` error kind to `internal/core/errors.go`. Map it to HTTP 503 in `httpapi` and `web`, and confirm that `toolError` passes its message through. Verify with error-mapping tests.
- [x] 3.3 Add an optional `objectStore` to `core.Service`. Change `AddAttachment` to authorize and validate first, then generate the attachment ID, put raster images (not SVG) under `attachments/<collection_id>/<id>`, and commit the row with `storage_key`. If the commit fails, queue the key. If the put fails, return `Unavailable` and create no row. Verify with `attachments_test.go` using an in-memory fake. Cover: a JPEG uses the store; PDF and SVG files stay in PostgreSQL; no store keeps current behavior; a size limit, the 20-file limit, or a read token writes no object; a put failure creates no row; a commit failure queues the key.
- [x] 3.4 Change `GetAttachmentContent` to return an `io.ReadCloser` for both backends. SeaweedFS-backed rows return `Unavailable` when no store is configured or the store fails. Non-members get `NotFound` before any object read. Verify with core tests for both backends, the outage case, and the non-member case. The non-member test checks that the fake recorded no `Get` call.

## 4. Download, cleanup, and serve wiring

- [x] 4.1 Move the download header and streaming logic from `internal/httpapi/attachments.go` and `internal/web/attachments.go` into one shared helper. Set `Content-Length` from `size_bytes`. Verify with HTTP tests. A SeaweedFS-backed PNG is served inline with `nosniff` and the right length. An HTML file is still served as an attachment. A store outage returns 503 through the REST and web paths.
- [x] 4.2 Add `core.Service.PurgeDeletedObjects(ctx, limit)`. It claims rows with `FOR UPDATE SKIP LOCKED`, deletes each object, removes the row on success, and records `attempts` and `last_error` on failure. Verify with tests: queued keys are deleted, a failing store keeps its rows and increments `attempts`, and a missing object counts as success.
- [x] 4.3 Wire up storage in `cmd/memi serve`. Build the store from the configuration. Log the storage mode without secrets. Run `BucketExists` and log a warning when it fails. When storage is disabled but SeaweedFS-backed rows exist, log a warning with their count. Start the purge loop, which runs every minute and after deletes, and stops with the server context. Verify with `cmd/memi/main_test.go` and a manual `memi serve` run with and without `MEMI_S3_*` set.
- [x] 4.4 Document SeaweedFS in `docs/dokploy.md` and `docs/architecture.md`. Cover: an internal S3 gateway address, a private bucket, a scoped S3 identity, removing the public filer and master domains, outage behavior, backing up PostgreSQL and the bucket together, and the rollback limit. Update the `attach_file` section of `docs/mcp.md` to say where images are stored. Verify by following the documented steps in task 5.1.

## 5. Integration

- [x] 5.1 Start a local SeaweedFS (`weed server -s3`) with a bucket and an identity, and run Memi against it. Through MCP, call `create_collection`, `save_type`, `remember`, and `attach_file` with a base64 PNG. Check that the object exists in the bucket, that the image downloads through its Memi URL with the token and returns 404 to a non-member, and that `get_entry` never shows a SeaweedFS address. Stop SeaweedFS and check that a new image upload returns the unavailable error, `get_entry` still works, and deleting the entry succeeds. Restart SeaweedFS and check that the purge loop removes the object.
- [x] 5.2 Run `make lint` and `make test` with `MEMI_TEST_S3_ENDPOINT` set and unset, and verify that both runs pass.
