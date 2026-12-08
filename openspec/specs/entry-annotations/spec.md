# entry-annotations Specification

## Purpose
Let people and agents append attributed, non-editable notes to an entry across MCP, REST and the web app, without changing the entry itself.

## Requirements
### Requirement: Annotate an entry
The system SHALL let any actor with the editor role on an entry's collection append an annotation to the entry: a plain-text note of 1 to 10,000 characters. An entry SHALL hold any number of annotations up to 200. Each annotation SHALL record the user who wrote it, the API token used (or "web"), and its creation time. Read-scope tokens and viewers SHALL NOT annotate.

#### Scenario: Agent annotates the same entry twice
- **WHEN** an agent with a write-scope token named "Claude on laptop" annotates an entry with "Paid by card" and later with "Receipt attached"
- **THEN** the entry has both annotations in creation order, each attributed to the token's user via "Claude on laptop"

#### Scenario: Empty or oversized note
- **WHEN** an actor annotates with only whitespace or with more than 10,000 characters
- **THEN** the request fails with a validation error on the `text` field and nothing is stored

#### Scenario: Viewer cannot annotate
- **WHEN** a viewer of the collection tries to annotate an entry
- **THEN** the request is refused as forbidden

#### Scenario: Limit reached
- **WHEN** an entry already has 200 annotations and an actor adds another
- **THEN** the request fails with a validation error explaining the limit

### Requirement: Read annotations
The system SHALL return an entry's annotations, oldest first, to every member who can read the entry: on the web entry page, in the MCP `get_entry` result and in `GET /api/v1/entries/{id}`. Entry listings SHALL carry each entry's annotation count.

#### Scenario: Agent reads the history
- **WHEN** an agent calls `get_entry` on an entry with two annotations
- **THEN** the result lists both with author name, token name, time and text

#### Scenario: Feed shows the count
- **WHEN** an entry has three annotations
- **THEN** its feed row shows that it has three notes

### Requirement: Delete an annotation
Annotations SHALL NOT be editable. The user who wrote an annotation (through any of their tokens or the web) or an owner of the collection SHALL be able to delete it; other members SHALL get a forbidden error. Deleting an entry SHALL delete its annotations.

#### Scenario: Author deletes their note
- **WHEN** the author deletes their annotation from the entry page
- **THEN** it no longer appears and the other annotations are unchanged

#### Scenario: Another editor cannot delete
- **WHEN** an editor who did not write an annotation tries to delete it
- **THEN** the request is refused as forbidden and the annotation remains

### Requirement: Annotation interfaces
The MCP server SHALL offer an `annotate` tool (entry id, text) returning the stored annotation and a `delete_annotation` tool (annotation id). The REST API SHALL offer `POST /api/v1/entries/{id}/annotations` with body `{"text": ...}` returning 201 and the annotation, and `DELETE /api/v1/annotations/{id}` returning 204. Unknown or inaccessible ids SHALL be not found.

#### Scenario: REST annotate
- **WHEN** a client posts `{"text": "Called, moved to Friday"}` to `/api/v1/entries/{id}/annotations`
- **THEN** the response is 201 with the annotation's id, text, author, token name and creation time
