# Spec Delta

## Purpose

Store image attachments in SeaweedFS when an operator configures it, while Memi keeps the entry association, metadata, and access control.

## ADDED Requirements

### Requirement: Enable SeaweedFS storage

Memi SHALL enable SeaweedFS storage only when `MEMI_S3_ENDPOINT`, `MEMI_S3_BUCKET`, `MEMI_S3_ACCESS_KEY`, and `MEMI_S3_SECRET_KEY` are all set. `MEMI_S3_ENDPOINT` SHALL be the `http` or `https` URL of the SeaweedFS S3 gateway. `MEMI_S3_REGION` SHALL default to `us-east-1`. Startup logs SHALL state the storage mode and SHALL never include the secret key.

#### Scenario: Storage not configured

- **WHEN** Memi starts without any `MEMI_S3_*` variables
- **THEN** it starts normally and stores every attachment in PostgreSQL as before

### Requirement: Reject incomplete storage configuration

If only some of the required `MEMI_S3_*` variables are set, or the endpoint is not an `http` or `https` URL, startup SHALL fail with an error that names each problem variable.

#### Scenario: Partial configuration

- **WHEN** `MEMI_S3_ENDPOINT` is set but `MEMI_S3_SECRET_KEY` is missing
- **THEN** startup fails with an error naming `MEMI_S3_SECRET_KEY`

### Requirement: Store new raster images in SeaweedFS

When SeaweedFS storage is enabled, each new attachment with a normalized `image/*` content type, except `image/svg+xml`, SHALL be written to the configured bucket before its metadata is committed. The same rule SHALL apply to web, REST, and MCP `attach_file` uploads. PostgreSQL SHALL keep the attachment's metadata and object key, but not its bytes.

#### Scenario: Agent attaches a photo

- **WHEN** SeaweedFS storage is enabled and an agent calls `attach_file` with a base64 JPEG for an entry it can edit
- **THEN** the image bytes are stored as one object in the configured bucket
- **AND** the attachment is listed on the entry with its filename, `image/jpeg` type, size, uploader, and Memi download URL

### Requirement: Keep other files in PostgreSQL

Memi SHALL store these attachments in PostgreSQL:

- non-image files
- SVG files
- uploads made while SeaweedFS storage is disabled
- attachments that existed before SeaweedFS storage was enabled

#### Scenario: PDF stays in PostgreSQL

- **WHEN** SeaweedFS storage is enabled and a user uploads a PDF
- **THEN** the PDF is stored in PostgreSQL and no object is written

### Requirement: Validate before writing objects

The existing editor-role, write-scope, size-limit, and per-entry-limit checks SHALL run before any object is written.

#### Scenario: Rejected upload writes no object

- **WHEN** an image upload exceeds the size limit, targets an entry that already has 20 attachments, or comes from a read-scope token
- **THEN** the upload is rejected with the existing error and no object is written

### Requirement: Fail image uploads during an outage

When the SeaweedFS gateway rejects an image write or cannot be reached, the upload SHALL fail with a retryable `unavailable` error. REST responses and attachment downloads SHALL use HTTP 503, and the web upload form SHALL show the message like its other upload errors. Memi SHALL create no attachment and SHALL NOT fall back to PostgreSQL. Downloading a SeaweedFS-backed attachment while the gateway is unavailable, or while storage is disabled, SHALL return the same error.

#### Scenario: Image upload during an outage

- **WHEN** the SeaweedFS gateway is down and an agent attaches a PNG
- **THEN** the tool returns an error saying file storage is temporarily unavailable and to retry later
- **AND** the entry gains no attachment

### Requirement: Keep reads working during an outage

A SeaweedFS outage SHALL NOT affect entry reads, attachment metadata, PostgreSQL-backed attachments, or tools that do not read image bytes.

#### Scenario: Reading an entry during an outage

- **WHEN** the SeaweedFS gateway is down and an agent calls `get_entry` on an entry with a SeaweedFS-backed image
- **THEN** the entry and the image's metadata and Memi URL are returned normally

### Requirement: Access to SeaweedFS-backed attachments

Memi SHALL serve SeaweedFS-backed attachments only through the existing authenticated Memi attachment URLs, with the same membership checks and response headers as PostgreSQL-backed attachments. Memi SHALL never expose the bucket name, object key, gateway address, a presigned URL, or credentials through the web app, REST API, or MCP. Attachment IDs, URLs, and response fields SHALL stay the same regardless of where the bytes are stored.

#### Scenario: Member downloads an image

- **WHEN** a collection member opens the URL of a SeaweedFS-backed PNG
- **THEN** Memi returns the image inline with its stored content type, `X-Content-Type-Options: nosniff`, and the stored size as `Content-Length`

#### Scenario: Non-member requests an image

- **WHEN** a user who is not a member of the collection opens the URL of a SeaweedFS-backed image
- **THEN** the response is 404 and Memi does not read the object

### Requirement: Clean up SeaweedFS objects

Removing a SeaweedFS-backed attachment SHALL delete its metadata immediately and SHALL schedule its object for deletion in the same transaction. This SHALL apply when an attachment is removed directly or when an entry, a collection, or a user's personal collection is deleted. Memi SHALL retry scheduled deletions in the background until they succeed. An object that is already missing SHALL count as deleted. A SeaweedFS outage SHALL NOT block or roll back the deletion that the user requested.

#### Scenario: Entry deleted during an outage

- **WHEN** the SeaweedFS gateway is down and an editor deletes an entry with two SeaweedFS-backed images
- **THEN** the entry and its attachments disappear from Memi immediately
- **AND** both objects are deleted from the bucket after the gateway is reachable again

#### Scenario: Collection deleted

- **WHEN** an owner deletes a collection that contains SeaweedFS-backed images
- **THEN** every object for those images is scheduled for deletion and later removed from the bucket
