package core

import (
	"context"
	"encoding/json"
	"fmt"
)

// DefaultTypes returns the seven editable entry types every new collection
// starts with (specs/entry-types, "Default types"). Position follows slice order.
func DefaultTypes() []EntryType {
	return []EntryType{
		{
			Key: "note", Name: "Note", Icon: "📝", Color: "#6b7280",
			Description: "Free-form memory: something worth remembering that does not fit another type. Put the content in the body.",
			Fields:      []FieldDef{},
		},
		{
			Key: "event", Name: "Event", Icon: "📅", Color: "#2563eb", DateField: "starts_at",
			Description: "Something happening at a specific time: appointment, trip, birthday party. Set starts_at (and ends_at if it has a duration).",
			Fields: []FieldDef{
				{Key: "starts_at", Label: "Starts", Kind: KindDateTime, Required: true},
				{Key: "ends_at", Label: "Ends", Kind: KindDateTime},
				{Key: "location", Label: "Location", Kind: KindText},
			},
		},
		{
			Key: "reminder", Name: "Reminder", Icon: "⏰", Color: "#d97706", DateField: "remind_at",
			Description: "Something to be reminded of at a given time. Set remind_at; set done to true once handled.",
			Fields: []FieldDef{
				{Key: "remind_at", Label: "Remind at", Kind: KindDateTime, Required: true},
				{Key: "done", Label: "Done", Kind: KindBoolean},
			},
		},
		{
			Key: "task", Name: "Task", Icon: "✅", Color: "#059669", DateField: "due",
			Description: "A to-do, optionally with a due date and an assignee (a member of the collection). Set done to true when finished.",
			Fields: []FieldDef{
				{Key: "due", Label: "Due", Kind: KindDate},
				{Key: "done", Label: "Done", Kind: KindBoolean},
				{Key: "assignee", Label: "Assignee", Kind: KindPerson},
			},
		},
		{
			Key: "goal", Name: "Goal", Icon: "🎯", Color: "#7c3aed", DateField: "target_date",
			Description: "A longer-term goal with an optional target date and a progress number.",
			Fields: []FieldDef{
				{Key: "target_date", Label: "Target date", Kind: KindDate},
				{Key: "progress", Label: "Progress", Kind: KindNumber},
				{Key: "status", Label: "Status", Kind: KindSelect, Options: []string{"active", "achieved", "dropped"}},
			},
		},
		{
			Key: "expense", Name: "Expense", Icon: "💸", Color: "#dc2626", DateField: "spent_on",
			Description: "Money spent. Set amount (a number in the collection currency), category, who paid, and the date it was spent.",
			Fields: []FieldDef{
				{Key: "amount", Label: "Amount", Kind: KindMoney, Required: true},
				{Key: "category", Label: "Category", Kind: KindSelect, Options: []string{
					"groceries", "housing", "utilities", "transport", "health", "dining", "entertainment", "shopping", "travel", "other"}},
				{Key: "paid_by", Label: "Paid by", Kind: KindPerson},
				{Key: "spent_on", Label: "Spent on", Kind: KindDate},
			},
		},
		{
			Key: "debt", Name: "Debt", Icon: "🤝", Color: "#be185d", DateField: "due",
			Description: "Money owed between people (outsiders can be named in free text). Set settled to true once paid back.",
			Fields: []FieldDef{
				{Key: "amount", Label: "Amount", Kind: KindMoney, Required: true},
				{Key: "owed_by", Label: "Owed by", Kind: KindText},
				{Key: "owed_to", Label: "Owed to", Kind: KindText},
				{Key: "due", Label: "Due", Kind: KindDate},
				{Key: "settled", Label: "Settled", Kind: KindBoolean},
			},
		},
	}
}

// OverviewDashboardName is the name of the seeded starter dashboard.
const OverviewDashboardName = "Overview"

// DefaultOverviewViews returns the views of the seeded "Overview" dashboard
// (specs/dashboards, "Starter dashboard").
func DefaultOverviewViews() []View {
	notDone := Where{Field: "done", Op: "neq", Value: true}
	return []View{
		{
			Title: "Coming up", Kind: ViewList, Width: WidthFull, Limit: 10,
			Filter: Filter{Types: []string{"event", "reminder", "task"}, Range: "next_30d", Where: []Where{notDone}, Sort: "date_asc"},
		},
		{
			Title: "Spent this month", Kind: ViewMetric, Width: WidthHalf, Op: "sum", Field: "amount",
			Filter: Filter{Types: []string{"expense"}, Range: "this_month"},
		},
		{
			Title: "Spending by category", Kind: ViewBreakdown, Width: WidthHalf, Op: "sum", Field: "amount", GroupBy: "category",
			Filter: Filter{Types: []string{"expense"}, Range: "this_month"},
		},
		{
			Title: "Open debts", Kind: ViewTable, Width: WidthFull, Limit: 20,
			Columns: []string{"title", "amount", "owed_by", "owed_to", "due"},
			Filter:  Filter{Types: []string{"debt"}, Where: []Where{{Field: "settled", Op: "neq", Value: true}}},
		},
		{
			Title: "Goals", Kind: ViewTable, Width: WidthHalf, Limit: 20,
			Columns: []string{"title", "status", "progress", "target_date"},
			Filter:  Filter{Types: []string{"goal"}, Where: []Where{{Field: "status", Op: "eq", Value: "active"}}},
		},
		{
			Title: "Recent notes", Kind: ViewList, Width: WidthHalf, Limit: 10,
			Filter: Filter{Types: []string{"note"}, Sort: "date_desc"},
		},
	}
}

// seedCollection inserts the default entry types and the Overview dashboard.
// It runs inside the transaction that creates the collection.
func seedCollection(ctx context.Context, tx querier, collectionID, createdBy string) error {
	for i, t := range DefaultTypes() {
		fields, err := json.Marshal(t.Fields)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO entry_types (collection_id, key, name, description, icon, color, date_field, fields, position)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			collectionID, t.Key, t.Name, t.Description, t.Icon, t.Color, t.DateField, fields, i); err != nil {
			return fmt.Errorf("seed type %s: %w", t.Key, err)
		}
	}
	views, err := json.Marshal(DefaultOverviewViews())
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO dashboards (collection_id, name, description, views, position, created_by)
		VALUES ($1, $2, $3, $4, 0, $5)`,
		collectionID, OverviewDashboardName, "Upcoming items, this month's spending, open debts and goals.", views, nullIfEmpty(createdBy)); err != nil {
		return fmt.Errorf("seed dashboard: %w", err)
	}
	return nil
}

func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
