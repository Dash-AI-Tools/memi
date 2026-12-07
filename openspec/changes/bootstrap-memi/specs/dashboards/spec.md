# Spec Delta

## Purpose
Turn the collective memory into at-a-glance boards (upcoming events, this month's spending, open debts, goals) composed of filtered views that people and agents can create and read.

## ADDED Requirements

### Requirement: Dashboards and views
A collection SHALL have any number of dashboards, each with a name, optional description and an ordered list of up to 24 views. Each view SHALL have a title, a kind, a width (`full` or `half`) and a saved filter using the shared filter model. Editors SHALL be able to create, edit, reorder views of, and delete dashboards; viewers SHALL be able to see them.

#### Scenario: Build a spending board
- **WHEN** an editor creates dashboard "Money" with a metric view (sum of amount, type expense, range this_month) and a breakdown view (sum of amount by category, type expense, range this_month)
- **THEN** opening "Money" shows this month's total spend and per-category bars

#### Scenario: Invalid view configuration
- **WHEN** a metric view requests sum on a field that is not numeric in any of the filtered types
- **THEN** saving the dashboard fails with a validation error identifying the view

#### Scenario: Viewer cannot edit
- **WHEN** a viewer tries to create, edit or delete a dashboard
- **THEN** the action is refused

### Requirement: Entry list views
A `list` view SHALL show the matching entries (title, type, date, key fields) with a limit that defaults to 10. A `table` view SHALL show the matching entries as rows with chosen columns (title, type, date, author, tags, or field keys).

#### Scenario: List view default limit
- **WHEN** a list view has no limit and more than 10 entries match
- **THEN** it shows 10 entries

#### Scenario: Table view columns
- **WHEN** a table view chooses columns title, due and assignee
- **THEN** each row shows those three values for a matching entry

### Requirement: Aggregate views
A `metric` view SHALL show a single aggregate value (count, or sum/avg/min/max of a numeric field). A `breakdown` view SHALL show an aggregate grouped by a dimension (type, tag, author, field key, day, week, month), shown as labeled bars.

#### Scenario: Metric view
- **WHEN** a metric view computes count over type task
- **THEN** it shows the number of matching tasks

#### Scenario: Breakdown view by tag
- **WHEN** a breakdown view computes count grouped by tag
- **THEN** it shows one labeled bar per tag

### Requirement: Dashboard-wide filters
When viewing a dashboard, the viewer SHALL be able to apply dashboard-wide filters — date range (relative or absolute), author, tags and text query — which narrow every view on top of its saved filter. Dashboard-wide filters SHALL be reflected in the page URL so a filtered view can be bookmarked.

#### Scenario: Filter household board by person
- **WHEN** Ana opens "Overview" and selects author "Luis"
- **THEN** every view only counts and lists entries created by Luis, and the URL contains the author filter

### Requirement: Dashboard-wide override semantics
A dashboard-wide date range (relative, or absolute `from`/`to`) SHALL replace the date range of every view, and SHALL also apply to views that have none. A dashboard-wide author SHALL replace the view's author. Dashboard-wide tags SHALL be added to the view's tags. A dashboard-wide text query SHALL also have to match, in addition to the view's own query.

#### Scenario: Range override
- **WHEN** a dashboard is viewed with range "last_month" and one of its views has range "this_month" while another has none
- **THEN** both views use "last_month"

#### Scenario: Author override
- **WHEN** a view saved with author "Ana" is viewed with the dashboard-wide author "Luis"
- **THEN** that view covers entries created by Luis

#### Scenario: Tags and query are additive
- **WHEN** a view with tag "trip" and query "hotel" is viewed with dashboard-wide tag "2026" and query "paid"
- **THEN** it covers entries having both tags "trip" and "2026" and matching both text queries

### Requirement: Starter dashboard
New collections SHALL be seeded with an "Overview" dashboard containing: "Coming up" (list of events, reminders and tasks in next_30d, date ascending, not done), "Spent this month" (metric sum of amount over expense this_month), "Spending by category" (breakdown sum of amount by category over expense this_month), "Open debts", "Goals" and "Recent notes".

#### Scenario: Starter dashboard renders on empty collection
- **WHEN** a brand-new collection's Overview is opened
- **THEN** every view renders with an empty state and no errors

### Requirement: Starter dashboard table and list views
Within the "Overview" dashboard, "Open debts" SHALL be a table of debts where settled is not true with columns title, amount, owed_by, owed_to, due; "Goals" SHALL be a table of goals with status active; and "Recent notes" SHALL be a list of notes, newest first.

#### Scenario: Open debts excludes settled debts
- **WHEN** a collection has one settled and one unsettled debt
- **THEN** "Open debts" lists only the unsettled one

#### Scenario: Recent notes order
- **WHEN** a collection has several notes
- **THEN** "Recent notes" lists the newest first
