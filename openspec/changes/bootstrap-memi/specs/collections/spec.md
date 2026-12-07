# Spec Delta

## Purpose
Group memories into collections so one person can keep a private memory and several people (for example a couple running a household) can share one, with roles controlling who can read, write and administer.

## ADDED Requirements

### Requirement: Personal collection
Every user SHALL have exactly one personal collection, created at registration, named "<display name>'s memory" by default. A personal collection SHALL have only its owner as a member, SHALL NOT accept invites, and SHALL NOT be deletable.

#### Scenario: Personal collection exists after signup
- **WHEN** a user registers
- **THEN** they own one personal collection seeded with the default entry types and the starter dashboard

#### Scenario: Personal collection cannot be shared
- **WHEN** the owner tries to create an invite for their personal collection
- **THEN** the request is refused with an explanation that personal collections are private

### Requirement: Shared collections
A user SHALL be able to create shared collections with a name and optional description; the creator becomes its owner. Each collection SHALL have a URL-safe slug that is unique across the instance, a timezone (IANA name, default from configuration) and a currency code (ISO 4217, default from configuration) used for date ranges and money display. New collections SHALL be seeded with the default entry types and the starter dashboard.

#### Scenario: Create household collection
- **WHEN** Ana creates a collection named "Casa"
- **THEN** a collection with a unique slug derived from "Casa" exists, Ana is its owner, and it contains the default types and the "Overview" dashboard

### Requirement: Membership roles
Collection members SHALL have one role: `owner` (everything, including members, invites, settings, deletion), `editor` (read and write entries, attachments, types and dashboards), or `viewer` (read only). A collection SHALL always keep at least one owner. Users who are not members SHALL NOT be able to see that a collection exists; requests for it SHALL behave as not found.

#### Scenario: Viewer cannot write
- **WHEN** a viewer tries to create or edit an entry, type or dashboard in the collection
- **THEN** the operation is refused with a permission error

#### Scenario: Non-member access
- **WHEN** a user who is not a member requests a collection, its entries or attachments by id or slug
- **THEN** the response is "not found"

#### Scenario: Last owner protected
- **WHEN** the only owner tries to leave the collection or downgrade their own role
- **THEN** the change is refused until another owner exists

### Requirement: Invitations
Owners of a shared collection SHALL be able to create invite links with a role (editor or viewer) that expire after 7 days and can be used once. Opening a valid invite while signed in SHALL add the user to the collection; opening it while signed out SHALL let the person sign in or sign up (even when open signup is disabled) and then join. Owners SHALL be able to list and revoke pending invites.

#### Scenario: Partner joins via invite
- **WHEN** Ana creates an editor invite for "Casa" and Luis opens the link, signs up and confirms
- **THEN** Luis is an editor of "Casa" and the invite can no longer be used

#### Scenario: Expired invite
- **WHEN** someone opens an invite older than 7 days or one that was already used or revoked
- **THEN** the system shows that the invite is invalid and does not grant membership

### Requirement: Member management
Owners SHALL be able to change a member's role and remove members. Any non-owner member SHALL be able to leave a shared collection. Owners SHALL be able to rename the collection, edit its description, timezone and currency, and delete a shared collection, which removes all its entries, attachments, types and dashboards.

#### Scenario: Remove member
- **WHEN** an owner removes Luis from "Casa"
- **THEN** Luis can no longer see "Casa", and entries he authored remain with his attribution

#### Scenario: Delete shared collection
- **WHEN** an owner confirms deletion of a shared collection by typing its name
- **THEN** the collection and all of its contents are permanently removed

### Requirement: Default collection resolution
When a caller does not specify a collection, the system SHALL use the token's default collection if set and still accessible, otherwise the caller's personal collection. Callers SHALL be able to reference a collection by id, slug, or case-insensitive exact name among collections they belong to.

#### Scenario: Agent omits collection
- **WHEN** an agent with a token whose default collection is "Casa" writes an entry without naming a collection
- **THEN** the entry is stored in "Casa"

#### Scenario: Reference by name
- **WHEN** an agent passes collection "casa"
- **THEN** it resolves to the member's collection named "Casa"
