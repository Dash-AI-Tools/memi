# Spec Delta

## Purpose
Give people a public landing page that explains and helps install Memi, and a small authenticated web app to browse and curate the same memory their agents use.

## ADDED Requirements

### Requirement: Landing page
The root URL SHALL serve a public landing page explaining Memi (collective memory for AI agents, personal or shared, household example), how agents connect over MCP, how to self-host (Docker Compose / Dokploy), and links to sign in, sign up (when signup is open) and the source repository. Signed-in visitors SHALL see a link to open the app. The page SHALL be responsive, render without JavaScript, and meet WCAG 2.1 AA contrast.

#### Scenario: Visitor opens root
- **WHEN** a signed-out visitor opens `/`
- **THEN** they see the product explanation, an MCP connection example, self-host instructions, and sign in / sign up actions

### Requirement: Entry feed
Signed-in users SHALL be able to switch between their collections and, in a collection, see entries newest first with a filter bar (text query, type, tag, author, date range) and open an entry.

#### Scenario: Filter the feed
- **WHEN** a member selects type "expense" and author "Luis" in the filter bar
- **THEN** the feed lists only expenses created by Luis

### Requirement: Entry display
Entries SHALL show type icon/name, title, description, field values formatted by kind (money with currency, dates in the collection timezone, person names), tags, author and token name, and attachments.

#### Scenario: Entry detail
- **WHEN** a member opens an expense with amount 40 in a EUR collection
- **THEN** the amount is shown as money in EUR together with the author and token name

### Requirement: Entry editing
Signed-in users with write access SHALL be able to create entries with a form generated from the chosen type's fields, edit and delete entries, and upload, download and delete attachments.

#### Scenario: Add an expense from the browser
- **WHEN** Ana picks type "expense" in "Casa", fills amount 40, category "dining" and saves
- **THEN** the entry appears at the top of the feed attributed to Ana (web)

#### Scenario: Validation errors in forms
- **WHEN** a form is submitted with an invalid or missing required field
- **THEN** the form is re-shown with the entered values preserved and the error next to the field

### Requirement: Type management UI
Editors SHALL be able to list, create, edit and delete (when unused) entry types, including editing field rows (key, label, kind, required, options, currency) and choosing the date field.

#### Scenario: Add a field
- **WHEN** an editor adds a field "store" of kind text to "expense" and saves
- **THEN** new expense forms show the "store" input

### Requirement: Dashboard UI
Users SHALL be able to list a collection's dashboards, open one with the dashboard-wide filter bar, and (as editors) create, edit and delete dashboards and their views through forms, without writing JSON.

#### Scenario: Open Overview
- **WHEN** a member opens a collection's "Overview" dashboard
- **THEN** each view renders (lists, tables, metric numbers, breakdown bars) honoring saved and dashboard-wide filters

### Requirement: Collection, member and token management UI
Users SHALL be able to create shared collections; owners SHALL be able to edit settings, manage members and roles, create, copy and revoke invite links, and delete a shared collection. Users SHALL be able to create and revoke API tokens; after creating a token the page SHALL show the secret once together with ready-to-copy connection instructions for Claude Code (`claude mcp add --transport http ...`), generic MCP JSON client configuration, and a curl example, all using the instance's base URL.

#### Scenario: Connect an agent
- **WHEN** Luis creates a token "Claude Code"
- **THEN** the page shows the secret once and a copyable `claude mcp add --transport http memi <base-url>/mcp --header "Authorization: Bearer <token>"` command

### Requirement: Accessible, script-light UI
The app SHALL be server-rendered and fully usable without JavaScript except for optional conveniences (copy buttons, adding field rows, confirm dialogs). Forms SHALL have labels, errors SHALL be associated with fields, focus states SHALL be visible, and layouts SHALL work from 360 px wide screens up.

#### Scenario: Mobile use
- **WHEN** the app is opened on a 375 px wide phone
- **THEN** navigation, feed, forms and dashboards are usable without horizontal scrolling
