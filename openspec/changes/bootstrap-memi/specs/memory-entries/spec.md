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
The system SHALL provide one filter model used consistently by agents, the API, the web app and dashboards, with these optional, combinable criteria:
- collection (defaults per collection resolution rules)
- types (any of a list of type keys)
- tags (entry has all listed tags)
- text query (full-text match over title, description, tags and text field values; supports quoted phrases, OR and -exclusion)
- author (user id, email, display name or "me")
- primary date range: absolute `from`/`to` (inclusive dates or datetimes) or a relative range: `today`, `yesterday`, `this_week`, `last_week`, `this_month`, `last_month`, `this_year`, `last_7d`, `last_30d`, `next_7d`, `next_30d`, `upcoming` (from now on), `past` (before now), evaluated in the collection timezone (weeks start Monday)
- field conditions: field key, operator (`eq`, `neq`, `gt`, `gte`, `lt`, `lte`, `contains`, `exists`, `not_exists`), value
- sort: `date_desc` (default), `date_asc`, `created_desc`, `updated_desc`, `relevance` (only with a text query)
- limit (default 20, max 200) and offset
Results SHALL include the total number of matches.

#### Scenario: Upcoming reminders
- **WHEN** an agent searches types [reminder] with range next_7d and field condition done neq true
- **THEN** it receives not-done reminders whose primary date is within the next 7 days in the collection timezone, soonest first when sorted date_asc

#### Scenario: Text search
- **WHEN** a user searches "dentist -cancelled"
- **THEN** entries mentioning dentist but not cancelled are returned

#### Scenario: Unknown type in filter
- **WHEN** a filter names a type key that does not exist in the collection
- **THEN** the request fails with an error listing the collection's type keys

### Requirement: Aggregation
The system SHALL compute aggregates over the entries matching a filter: `count`, or `sum` / `avg` / `min` / `max` of a number or money field, optionally grouped by one of: `type`, `tag`, `author`, a select/person/boolean/text field key, `day`, `week`, or `month` (of the primary date, in the collection timezone). Entries without a numeric value for the field SHALL be ignored for sum/avg/min/max. Grouped results SHALL be ordered by value descending, except time groups which SHALL be chronological.

#### Scenario: Monthly spend by category
- **WHEN** an agent asks for sum of amount over type expense, range this_month, grouped by category
- **THEN** it receives one row per category with the summed amount, largest first, and the overall total

#### Scenario: Aggregate on non-numeric field
- **WHEN** a sum is requested on a text field
- **THEN** the request fails with an error that the field is not numeric
