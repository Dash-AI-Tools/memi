# Spec Delta

## Purpose
Turn the collective memory into at-a-glance boards (upcoming events, this month's spending, open debts, goals) composed of filtered views that people and agents can create and read.

## ADDED Requirements

### Requirement: Dashboards and views
A collection SHALL have any number of dashboards, each with a name, optional description and an ordered list of up to 24 views. Each view SHALL have a title, a kind, a width (`full` or `half`) and a saved filter using the shared filter model. View kinds:
- `list`: matching entries (title, type, date, key fields), with a limit (default 10).
- `table`: matching entries as rows with chosen columns (title, type, date, author, tags, or field keys).
- `metric`: a single aggregate value (count, or sum/avg/min/max of a numeric field).
- `breakdown`: an aggregate grouped by a dimension (type, tag, author, field key, day, week, month), shown as labeled bars.
Editors SHALL be able to create, edit, reorder views of, and delete dashboards; viewers SHALL be able to see them.

#### Scenario: Build a spending board
- **WHEN** an editor creates dashboard "Money" with a metric view (sum of amount, type expense, range this_month) and a breakdown view (sum of amount by category, type expense, range this_month)
- **THEN** opening "Money" shows this month's total spend and per-category bars

#### Scenario: Invalid view configuration
- **WHEN** a metric view requests sum on a field that is not numeric in any of the filtered types
- **THEN** saving the dashboard fails with a validation error identifying the view

### Requirement: Dashboard-wide filters
When viewing a dashboard, the viewer SHALL be able to apply dashboard-wide filters — date range (relative or absolute), author, tags and text query — which narrow every view on top of its saved filter. A dashboard-wide date range SHALL replace the date range of views that have one. Dashboard-wide filters SHALL be reflected in the page URL so a filtered view can be bookmarked.

#### Scenario: Filter household board by person
- **WHEN** Ana opens "Overview" and selects author "Luis"
- **THEN** every view only counts and lists entries created by Luis, and the URL contains the author filter

### Requirement: Starter dashboard
New collections SHALL be seeded with an "Overview" dashboard containing: "Coming up" (list of events, reminders and tasks in next_30d, date ascending, not done), "Spent this month" (metric sum of amount over expense this_month), "Spending by category" (breakdown sum of amount by category over expense this_month), "Open debts" (table of debts where settled is not true with columns title, amount, owed_by, owed_to, due), "Goals" (table of goals with status active), and "Recent notes" (list of notes, newest first).

#### Scenario: Starter dashboard renders on empty collection
- **WHEN** a brand-new collection's Overview is opened
- **THEN** every view renders with an empty state and no errors
