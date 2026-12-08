## 1. Database

- [x] 1.1 Add migration `0002_annotations_assignees.sql` creating `entry_annotations` and `entry_assignees` with indexes and the one-kind CHECK

## 2. Core: assignees

- [x] 2.1 Add `Assignee` type, `Entry.Assignees` and `Entry.AnnotationCount`; load both in `collectEntries`
- [x] 2.2 Resolve assignee references (person refs, `agent:<name|id>`, `agent:me`) with validation messages listing candidates; add `ListAgents` for pickers
- [x] 2.3 Accept `Assignees` on `CreateEntryInput` and `UpdateEntryInput` (replace set; nil keeps) and store them in the same transaction as the entry
- [x] 2.4 Remove assignees on token revoke and on member removal/leave
- [x] 2.5 Add `Filter.Assignee` (person, agent, `nobody`) to the compiled filter
- [x] 2.6 Core tests for assignment, clean-up and filtering
- [x] 2.7 Drop the `assignee` person field from the seeded task type (new collections only); move person-field tests to `expense.paid_by`

## 3. Core: annotations

- [x] 3.1 Add `Annotation`, `AddAnnotation`, `ListAnnotations`, `DeleteAnnotation` with limits and author-or-owner deletion
- [x] 3.2 Core tests for annotations (multiple, limits, permissions, cascade)

## 4. MCP

- [x] 4.1 `annotate` and `delete_annotation` tools
- [x] 4.2 `assignees` on `remember` and `update_entry`; `assignee` in the filter; assignees, annotation count and annotations in entry outputs and texts
- [x] 4.3 MCP tests

## 5. REST

- [x] 5.1 `POST /api/v1/entries/{id}/annotations`, `DELETE /api/v1/annotations/{id}`, annotations in `GET /api/v1/entries/{id}`, `assignee` query parameter
- [x] 5.2 REST tests

## 6. Web

- [x] 6.1 Entry page: assignees row, annotations list with delete for author/owner, add-note form for editors
- [x] 6.2 Entry form: "Assigned to" picker of members and agents
- [x] 6.3 Feed rows show assignees and note count; feed filter gains "Assigned to"; dashboard view filter gains "Assigned to"
- [x] 6.4 Web tests and a visual check at desktop and phone widths
