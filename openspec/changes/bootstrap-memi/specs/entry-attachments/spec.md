# Spec Delta

## Purpose
Keep files related to a memory (receipts, photos, PDFs) attached to the entry, retrievable only by members of its collection.

## ADDED Requirements

### Requirement: Attach files to entries
Members with write access SHALL be able to attach files to an entry, from the web app (multipart upload), the REST API (multipart upload) or MCP (base64 content). Each attachment SHALL record filename, content type, size, uploader and upload time. A single file SHALL NOT exceed the configured maximum size (default 10 MB); an entry SHALL have at most 20 attachments.

#### Scenario: Agent attaches a receipt
- **WHEN** an agent sends a 300 KB PNG as base64 with filename "receipt.png" for an expense entry
- **THEN** the attachment is stored and listed on the entry with its size, type and uploader

#### Scenario: File too large
- **WHEN** a file larger than the configured maximum is uploaded
- **THEN** the upload is rejected with an error stating the limit and nothing is stored

#### Scenario: Invalid base64
- **WHEN** an agent sends content that is not valid base64
- **THEN** the call fails with a validation error

### Requirement: Download and removal
Attachments SHALL be downloadable by any member of the entry's collection via a stable URL authenticated by session cookie or bearer token. Downloads SHALL set `Content-Disposition` (inline only for raster images and PDF, never for SVG, otherwise attachment) and `X-Content-Type-Options: nosniff`. Members with write access SHALL be able to delete attachments. Deleting an entry or collection SHALL delete its attachments.

#### Scenario: Non-member download
- **WHEN** a user who is not a member of the collection requests an attachment URL
- **THEN** the response is 404

#### Scenario: HTML file served safely
- **WHEN** an uploaded `.html` file is downloaded
- **THEN** it is served as an attachment download, not rendered inline
