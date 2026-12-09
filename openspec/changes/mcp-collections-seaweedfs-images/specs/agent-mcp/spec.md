# Spec Delta

## Purpose

Give agents a way to create and use a collection on behalf of the person who owns their Memi token.

## ADDED Requirements

### Requirement: Create a collection through MCP

MCP SHALL expose `create_collection {name, description?, timezone?, currency?}` to write-scoped tokens. It SHALL create a shared collection with the token owner as its sole initial member and owner, using the same validation, defaults, slug rules, built-in types, and Overview dashboard as the web app. The result SHALL include the collection ID, slug, name, description, timezone, currency, and caller role as structured content, plus a concise text response.

#### Scenario: Agent creates a collection

- **WHEN** a write-scoped token calls `create_collection` with a valid name and omits timezone and currency
- **THEN** the result identifies the new collection with the configured defaults and the `owner` role
- **AND** the agent can discover it with `list_collections` and immediately use its built-in types and Overview dashboard
- **AND** the token's previous default collection selection is preserved

#### Scenario: Agent defines types in the new collection

- **WHEN** the same token calls `save_type` with the new collection's slug
- **THEN** the type is created because the token owner is the collection's owner

#### Scenario: Read-only token cannot create a collection

- **WHEN** a read-scoped token calls `create_collection`
- **THEN** the tool returns an error about write scope and creates no collection

#### Scenario: Invalid collection fields

- **WHEN** a write-scoped token sends a blank name or invalid timezone or currency
- **THEN** the tool returns actionable validation errors for the affected fields and creates no collection
