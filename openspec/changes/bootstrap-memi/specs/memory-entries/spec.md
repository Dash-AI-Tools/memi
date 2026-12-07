# Spec Delta

## Purpose
Store the individual memories (typed entries with description, attributes, tags, dates and attribution) and let people and agents find, filter and summarize them.

## ADDED Requirements

### Requirement: Entry content
An entry SHALL belong to exactly one collection and one entry type of that collection, and SHALL have: an optional title (max 300 chars), an optional description text (max 100,000 chars), typed field data, a set of tags (lowercased, trimmed, max 32 tags, each max 64 chars), and a primary date. At least one of title or description SHALL be non-empty. The primary date SHALL be the value of the type's date field when present, otherwise the creation time.

#### Scenario: Agent writes an expense
- **WHEN** an agent writes type "expense", title "Supermarket", amount 82.4, category "groceries", spent_on "2026-12-05", tags ["Weekly "]
- **THEN** the entry is stored with tag "weekly", amount 82.4 and primary date 2026-12-05 in the collection timezone

#### Scenario: Empty entry rejected
- **WHEN** an entry is submitted with neither title nor description
- **THEN** it is rejected with a validation error

### Requirement: Attribution
Every entry SHALL record the user who created it, the API token name through which it was created (if any), the user who last updated it, and created/updated timestamps. Attribution SHALL be visible wherever entries are shown to people and agents.

#### Scenario: Shared household attribution
- **WHEN** Luis's agent "Grok on phone" records a reminder in "Casa" and Ana views it
- **THEN** Ana sees it was created by Luis via "Grok on phone"

### Requirement: Entry lifecycle
Members with write access SHALL be able to update any field of an entry (including moving it to another type in the same collection, subject to validation) and delete it. Deleted entries SHALL disappear from all reads, searches, aggregates and dashboards.

#### Scenario: Partial update
- **WHEN** an agent updates only the "done" field of a reminder
- **THEN** other fields are unchanged, updated-by and updated-at change

#### Scenario: Delete
- **WHEN** an editor deletes an entry
- **THEN** it no longer appears in searches, dashboards or by id

### Requirement: Search and filtering
The system SHALL provide one filter model used consistently by agents, the API, the web app and dashboards, with optional, combinable criteria. Results SHALL include the total number of matches. The criteria are specified in the requirements that follow.

#### Scenario: Combined criteria
- **WHEN** an agent searches types [expense] with tag "weekly" and author "me"
- **THEN** it receives only expenses that have the tag "weekly" and were created by the caller

#### Scenario: Text search
- **WHEN** a user searches "dentist -cancelled"
- **THEN** entries mentioning dentist but not cancelled are returned

#### Scenario: Unknown type in filter
- **WHEN** a filter names a type key that does not exist in the collection
- **THEN** the request fails with an error listing the collection's type keys

### Requirement: Basic filter criteria
The filter SHALL support these criteria:
- collection (defaults per collection resolution rules)
- types (any of a list of type keys)
- tags (entry has all listed tags)
- text query (full-text match over title, description, tags and text field values; supports quoted phrases, OR and -exclusion)
- author (user id, email, display name or "me")

#### Scenario: Tags require all
- **WHEN** an agent searches with tags ["trip", "2026"]
- **THEN** only entries having both tags are returned

### Requirement: Field conditions
The filter SHALL accept field conditions, each with a field key, an operator (`eq`, `neq`, `gt`, `gte`, `lt`, `lte`, `contains`, `exists`, `not_exists`) and a value; all conditions SHALL hold.

#### Scenario: Not done yet
- **WHEN** an agent searches with condition done neq true
- **THEN** entries without any done value are included

### Requirement: Primary date range
The filter SHALL accept a primary date range given either as absolute `from`/`to` (inclusive dates or datetimes; a date-only `to` covers the whole day) or as one relative range, evaluated in the collection timezone with weeks starting Monday. Combining a relative `range` with `from` or `to` SHALL be a validation error.

#### Scenario: Upcoming reminders
- **WHEN** an agent searches types [reminder] with range next_7d and field condition done neq true
- **THEN** it receives not-done reminders whose primary date is within the next 7 days in the collection timezone, soonest first when sorted date_asc

#### Scenario: Range combined with bounds
- **WHEN** a filter sets range "this_month" and from "2026-12-01"
- **THEN** the request fails with a validation error

### Requirement: Relative range names
The relative ranges SHALL be: `today`, `yesterday`, `this_week`, `last_week`, `this_month`, `last_month`, `this_year`, `last_7d`, `last_30d`, `next_7d`, `next_30d`, `upcoming` (from now on) and `past` (before now).

#### Scenario: Unknown range name
- **WHEN** a filter sets range "next_decade"
- **THEN** the request fails with an error listing the valid range names

### Requirement: Relative range boundaries
Day-based relative ranges SHALL cover whole calendar days in the collection timezone: `last_7d` and `last_30d` end today, and `next_7d` and `next_30d` start today and so include it. `upcoming` (from now on) and `past` (before now) SHALL use the exact current time.

#### Scenario: Task due today in next_7d
- **WHEN** an agent searches with range next_7d and a task is due today
- **THEN** the task is included

#### Scenario: Last 7 days ends today
- **WHEN** an agent searches with range last_7d
- **THEN** entries dated today are included and entries dated 7 days ago are not

### Requirement: Sorting and paging
The filter SHALL support sort `date_desc` (default), `date_asc`, `created_desc`, `updated_desc` and `relevance` (only with a text query), and a limit (default 20, max 200) with an offset.

#### Scenario: Relevance without query
- **WHEN** a search sorts by relevance without a text query
- **THEN** the request fails with an error asking for a query or another sort

#### Scenario: Paging
- **WHEN** a search sets limit 5 and offset 5
- **THEN** it returns the second page of five entries along with the total number of matches

### Requirement: Aggregation
The system SHALL compute aggregates over the entries matching a filter: `count`, or `sum` / `avg` / `min` / `max` of a number or money field, optionally grouped by one of: `type`, `tag`, `author`, a select/person/boolean/text field key, `day`, `week`, or `month` (of the primary date, in the collection timezone). Entries without a numeric value for the field SHALL be ignored for sum/avg/min/max. Grouped results SHALL be ordered by value descending, except time groups which SHALL be chronological.

#### Scenario: Monthly spend by category
- **WHEN** an agent asks for sum of amount over type expense, range this_month, grouped by category
- **THEN** it receives one row per category with the summed amount, largest first, and the overall total

#### Scenario: Aggregate on non-numeric field
- **WHEN** a sum is requested on a text field
- **THEN** the request fails with an error that the field is not numeric
