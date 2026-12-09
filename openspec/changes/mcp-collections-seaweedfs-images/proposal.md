# Proposal

## Why

Agents can discover collections and save memories through MCP, but someone has to create each shared collection in the web app first. Agents can already attach images, and operators with SeaweedFS need a way to store those image bytes there while keeping entry access under Memi's permissions.

## What Changes

- Add a `create_collection` MCP tool that gives the token owner the same collection, defaults, and owner role as web creation. Entry types can already be created through MCP with `save_type`, which a new collection's owner can call right away, so no new type tool is needed.
- Send newly uploaded raster images to a private SeaweedFS S3 bucket when configured. Reuse `attach_file` for MCP image uploads and keep the same behavior across the web and REST upload paths.
- Keep entry associations and attachment metadata in PostgreSQL. Serve existing and new attachments through the current authenticated Memi URLs, and clean up external objects after their attachments are deleted.
- Keep PostgreSQL storage for existing attachments, non-image files, and installations without SeaweedFS. Make the SeaweedFS outage and backup behavior explicit.

## Capabilities

### New Capabilities

These paths extend the unarchived `bootstrap-memi` deltas and will enter the main spec set when archived.

- `agent-mcp` — Authenticated collection creation by agents using the same rules as the web app.
- `entry-attachments` — SeaweedFS image storage, access, and cleanup for entry attachments.

### Modified Capabilities

None. The main spec set does not yet contain `agent-mcp` or `entry-attachments`.

## Impact

The change touches MCP tool registration and documentation, shared attachment handling, PostgreSQL migrations, and deployment configuration. SeaweedFS remains an optional external service. Existing attachment IDs and client request formats stay compatible.
