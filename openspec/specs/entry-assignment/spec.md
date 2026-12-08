# entry-assignment Specification

## Purpose
Let an entry be assigned to any mix of collection members and agents (members' API tokens), keep those assignee sets valid as tokens and memberships change, and filter entries by assignee.

## Requirements
### Requirement: Assign an entry
Every entry SHALL have an assignee set of zero to 20 assignees. An assignee SHALL be either a person (a current member of the entry's collection) or an agent (a non-revoked API token belonging to a current member). The set SHALL be given on create and replaced as a whole on update by actors with the editor role; omitting it on update SHALL leave it unchanged and an empty list SHALL clear it.

#### Scenario: Assign a person and an agent
- **WHEN** Ana creates an entry with assignees `["Luis", "agent:Claude on laptop"]`
- **THEN** the entry's assignees are Luis (person) and "Claude on laptop" (agent, owned by its user)

#### Scenario: Agent assigns itself
- **WHEN** an agent updates an entry with assignees `["agent:me"]`
- **THEN** the entry is assigned only to that agent's token

#### Scenario: Unknown agent
- **WHEN** an actor assigns `agent:Gemini` and no member has a token of that name
- **THEN** the request fails with a validation error on `assignees` naming the available agents

#### Scenario: Update without assignees keeps them
- **WHEN** an entry assigned to Luis is updated with only a new title
- **THEN** it is still assigned to Luis

### Requirement: Assignee references
Assignees SHALL be given as strings: a person is `me`, an email, a display name or a user id; an agent is `agent:` followed by the token's name or id, or `agent:me` for the calling token. Unknown or ambiguous references SHALL fail validation on the `assignees` field with a message listing the valid people or agents.

#### Scenario: Ambiguous agent name
- **WHEN** two members each have a token named "Claude" and an actor assigns `agent:Claude`
- **THEN** the request fails with a validation error listing both tokens with their owners and ids

### Requirement: Assignee sets stay valid
Revoking a token SHALL remove it from every assignee set. Removing a member from a collection (or the member leaving) SHALL remove that member and all of their tokens from the assignee sets of that collection's entries.

#### Scenario: Revoked agent drops off
- **WHEN** the owner of the "Cursor" token revokes it
- **THEN** no entry lists "Cursor" as an assignee

#### Scenario: Member leaves
- **WHEN** Luis leaves the shared collection
- **THEN** no entry of that collection is assigned to Luis or to any of Luis's tokens, and entries elsewhere are unchanged

### Requirement: Show and filter by assignee
Entries returned by every interface SHALL include their assignees with kind (person or agent), id and display name (agents also carry their owner's name). The shared filter model SHALL accept `assignee`: a person reference, an agent reference, or `nobody` for unassigned entries; it SHALL apply to search, aggregation, dashboard views, the MCP `search` tool, the REST `assignee` query parameter and the web feed.

#### Scenario: My open tasks
- **WHEN** Ana searches with assignee `me` and type `task`
- **THEN** only tasks assigned to Ana as a person are returned

#### Scenario: Unassigned entries
- **WHEN** a dashboard view filters with assignee `nobody`
- **THEN** it shows only entries with an empty assignee set

#### Scenario: Web picker
- **WHEN** an editor opens the entry form
- **THEN** an "Assigned to" control lists the collection's members and their active agents, with the current assignees selected
