# Spec Delta

## Purpose
Let each collection define what kinds of memories it holds (events, reminders, expenses, or anything custom) and which typed attributes each kind carries, so that agents and people record consistent, queryable data.

## ADDED Requirements

### Requirement: Entry type definition
Each collection SHALL have its own set of entry types. A type SHALL have a key (lowercase letters, digits, underscore; 1-32 chars; unique within the collection), a display name, an optional description (guidance for agents), an optional emoji icon, a color, an ordered list of field definitions, and an optional date field key designating which date or datetime field is the entry's primary date.

#### Scenario: Create custom type
- **WHEN** an editor creates type key "pet_vet" named "Vet visit" with fields pet (text, required), cost (money) and visit_at (datetime) and date field visit_at
- **THEN** the type is available in that collection only and entries of it take their primary date from visit_at

#### Scenario: Invalid key
- **WHEN** a type is created with key "Vet Visit!" or a key already used in the collection
- **THEN** the creation is rejected with a validation error naming the problem

### Requirement: Field kinds
A field definition SHALL have a key (same rules as type keys, unique within the type), a label, a kind, a required flag, and kind-specific options. Supported kinds SHALL be: `text`, `longtext`, `number`, `money`, `date`, `datetime`, `boolean`, `select`, `multiselect`, `person`, and `url`.

#### Scenario: Field definition
- **WHEN** an editor defines a field with key "amount", label "Amount", kind money and required true
- **THEN** the type has that field and entries of the type must provide it

### Requirement: Field value formats
Field values SHALL follow their kind: `money` is a number, and an optional currency on the field overrides the collection currency; `date` is YYYY-MM-DD; `datetime` is RFC 3339, and a value without offset is interpreted in the collection timezone; `select` is one of its listed options; `multiselect` is a subset of its listed options; `person` is a member of the collection.

#### Scenario: Datetime without offset
- **WHEN** an agent sets a datetime field to "2026-03-03T09:00:00" in a collection whose timezone is Europe/Madrid
- **THEN** the value is interpreted as 09:00 Madrid time

#### Scenario: Money currency override
- **WHEN** a money field sets currency "GBP" in a collection whose currency is EUR
- **THEN** values of that field are in GBP

#### Scenario: Select options enforced
- **WHEN** an entry sets a select field "category" to a value that is not in the field's options
- **THEN** the write is rejected and the error lists the allowed options

#### Scenario: Person field accepts flexible references
- **WHEN** an agent sets a person field to "me", a member's email, or a member's display name (case-insensitive, unambiguous)
- **THEN** the value is stored as that member's user id and displayed with their name

### Requirement: Entry data validation
Writes to entries SHALL validate the entry's field data against its type: required fields present, values of the right kind, unknown field keys rejected. Numeric strings SHALL be accepted for number and money fields and stored as numbers. Validation errors SHALL identify each failing field.

#### Scenario: Missing required field
- **WHEN** an agent creates an expense without its required amount
- **THEN** the write fails with an error naming the field "amount" as required

#### Scenario: Numeric coercion
- **WHEN** an agent sends amount "42.50" for a money field
- **THEN** the entry stores the number 42.5

### Requirement: Default types
New collections SHALL be seeded with these editable types:
- `note` (no fields)
- `event`: starts_at datetime (required, date field), ends_at datetime, location text
- `reminder`: remind_at datetime (required, date field), done boolean
- `task`: due date (date field), done boolean, assignee person
- `goal`: target_date date (date field), progress number, status select [active, achieved, dropped]

#### Scenario: Seeded scheduling and goal types present
- **WHEN** a new collection is created
- **THEN** it contains the types note, event, reminder, task and goal with the listed fields

### Requirement: Default money types
New collections SHALL also be seeded with these editable types:
- `expense`: amount money (required), category select [groceries, housing, utilities, transport, health, dining, entertainment, shopping, travel, other], paid_by person, spent_on date (date field)
- `debt`: amount money (required), owed_by text (who owes; free text so outsiders can be named), owed_to text, due date (date field), settled boolean

#### Scenario: Seeded types present
- **WHEN** a new collection is created
- **THEN** it contains exactly the seven default types (the five above and expense and debt) with the listed fields

### Requirement: Type evolution
Editors SHALL be able to edit a type's name, description, icon, color, date field and fields (add, relabel, reorder, change options, toggle required, remove). Changes SHALL NOT rewrite existing entries; values of removed fields SHALL be retained but hidden and ignored by validation on later edits. A type with existing entries SHALL NOT be deletable; an empty type SHALL be deletable.

#### Scenario: Remove a field
- **WHEN** an editor removes the "location" field from "event"
- **THEN** existing events keep their stored location data, the field no longer appears in forms or validation, and new events cannot set it

#### Scenario: Delete type in use
- **WHEN** an editor deletes a type that still has entries
- **THEN** the deletion is refused with the count of entries using it
