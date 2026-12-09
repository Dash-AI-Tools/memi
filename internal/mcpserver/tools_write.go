package mcpserver

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Dash-AI-Tools/memi/internal/core"
)

type deletedOut struct {
	Deleted bool   `json:"deleted" jsonschema:"true when the item was removed"`
	ID      string `json:"id" jsonschema:"id of the removed entry or note"`
}

// decodeBase64 accepts standard or URL-safe base64, padded or not, with
// optional whitespace and an optional data: URL prefix.
func decodeBase64(s string) ([]byte, error) {
	if strings.HasPrefix(s, "data:") {
		if i := strings.Index(s, ","); i >= 0 {
			s = s[i+1:]
		}
	}
	s = strings.Map(func(r rune) rune {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, s)
	s = strings.TrimRight(s, "=")
	for _, enc := range []*base64.Encoding{base64.RawStdEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(s); err == nil {
			return b, nil
		}
	}
	return nil, core.NewValidation("content_base64 is not valid base64", map[string]string{"content_base64": "encode the file bytes as standard base64"})
}

func registerWriteTools(s *mcp.Server, svc *core.Service) {
	addTool(s, "create_collection", "Create a collection",
		"Creates a shared collection with you (the token's owner) as its owner and only member, the built-in entry types and an Overview dashboard. Needs a write-scope token. Use it only when none of your collections (see list_collections) fits; then call save_type with the returned slug to add types. Your default collection does not change.",
		false, func(ctx context.Context, a core.Actor, in createCollectionIn) (collectionOut, string, error) {
			c, err := svc.CreateCollection(ctx, a, core.CreateCollectionInput{Name: in.Name, Description: in.Description,
				Timezone: in.Timezone, Currency: in.Currency})
			if err != nil {
				return collectionOut{}, "", err
			}
			out := collectionView(*c)
			return out, fmt.Sprintf("Created collection %q (slug %s, id %s) as %s; timezone %s, currency %s. Pass collection %q to other tools to use it.",
				out.Name, out.Slug, out.ID, out.Role, out.Timezone, out.Currency, out.Slug), nil
		})

	addTool(s, "save_type", "Create or replace an entry type",
		"Creates an entry type, or replaces the definition of an existing type when the key already exists (existing entries are kept as they are). Needs a write-scope token and the editor role. Prefer an existing type from list_types; define a new one only when none fits.",
		false, func(ctx context.Context, a core.Actor, in saveTypeIn) (typeOut, string, error) {
			col, err := svc.ResolveCollection(ctx, a, in.Collection)
			if err != nil {
				return typeOut{}, "", err
			}
			t, err := svc.SaveType(ctx, a, col.ID, in.toCore())
			if err != nil {
				return typeOut{}, "", err
			}
			out := typeView(*t)
			return out, "Saved type in " + col.Slug + ":\n" + typeText(out), nil
		})

	addTool(s, "remember", "Remember something",
		"Creates an entry in a collection, attributed to you and your token. Choose the most specific type (see list_types), put the type's attributes in data, use tags for topics. Search first to avoid duplicates. Returns the created entry including its id.",
		false, func(ctx context.Context, a core.Actor, in rememberIn) (entryOut, string, error) {
			col, err := svc.ResolveCollection(ctx, a, in.Collection)
			if err != nil {
				return entryOut{}, "", err
			}
			e, err := svc.CreateEntry(ctx, a, col.ID, core.CreateEntryInput{Type: in.Type, Title: in.Title, Body: in.Body,
				Data: in.Data, Tags: in.Tags, Date: in.Date, Assignees: in.Assignees})
			if err != nil {
				return entryOut{}, "", err
			}
			out := entryView(*e, true)
			return out, fmt.Sprintf("Saved %s entry in %s with id %s.\n%s", out.Type, col.Slug, out.ID, entryLine(out)), nil
		})

	addTool(s, "update_entry", "Update an entry",
		"Partially updates an entry: only the given parameters change. data keys are merged into the existing data and a null value clears a field; tags and assignees replace the old ones. To add a follow-up without rewriting the body, use annotate instead. Returns the updated entry.",
		false, func(ctx context.Context, a core.Actor, in updateEntryIn) (entryOut, string, error) {
			e, err := svc.UpdateEntry(ctx, a, in.ID, core.UpdateEntryInput{Type: in.Type, Title: in.Title, Body: in.Body,
				Data: in.Data, Tags: in.Tags, Date: in.Date, Assignees: in.Assignees})
			if err != nil {
				return entryOut{}, "", err
			}
			out := entryView(*e, true)
			return out, "Updated entry " + out.ID + ".\n" + entryLine(out), nil
		})

	addTool(s, "delete_entry", "Delete an entry",
		"Permanently deletes an entry and its attachments. Cannot be undone; only delete when asked to or when the entry is clearly a mistake.",
		false, func(ctx context.Context, a core.Actor, in idIn) (deletedOut, string, error) {
			if err := svc.DeleteEntry(ctx, a, in.ID); err != nil {
				return deletedOut{}, "", err
			}
			return deletedOut{Deleted: true, ID: in.ID}, "Deleted entry " + in.ID + ".", nil
		})

	addTool(s, "annotate", "Add a note to an entry",
		"Appends a note to an entry, attributed to you and your token, without changing the entry itself. Use it for follow-ups, progress and decisions (\"Paid by card\", \"Called, moved to Friday\"); an entry can collect many notes from people and agents. Notes cannot be edited. Returns the stored note.",
		false, func(ctx context.Context, a core.Actor, in annotateIn) (annotationOut, string, error) {
			n, err := svc.AddAnnotation(ctx, a, in.EntryID, in.Text)
			if err != nil {
				return annotationOut{}, "", err
			}
			out := annotationView(*n)
			return out, fmt.Sprintf("Added note %s to entry %s.", out.ID, in.EntryID), nil
		})

	addTool(s, "delete_annotation", "Delete a note",
		"Deletes one note from an entry. Only the note's author (any of their tokens) or an owner of the collection can delete it.",
		false, func(ctx context.Context, a core.Actor, in annotationIDIn) (deletedOut, string, error) {
			if err := svc.DeleteAnnotation(ctx, a, in.ID); err != nil {
				return deletedOut{}, "", err
			}
			return deletedOut{Deleted: true, ID: in.ID}, "Deleted note " + in.ID + ".", nil
		})

	addTool(s, "attach_file", "Attach a file to an entry",
		"Attaches a file (receipt, photo, PDF...) to an entry. Send the content as base64. The size limit is set by the server; an entry holds at most 20 files. Returns the attachment with its download URL.",
		false, func(ctx context.Context, a core.Actor, in attachIn) (attachmentOut, string, error) {
			data, err := decodeBase64(in.ContentBase64)
			if err != nil {
				return attachmentOut{}, "", err
			}
			at, err := svc.AddAttachment(ctx, a, in.EntryID, in.Filename, in.ContentType, data)
			if err != nil {
				return attachmentOut{}, "", err
			}
			out := attachmentView(*at)
			return out, fmt.Sprintf("Attached %s (%s, %d bytes) to entry %s: %s", out.Filename, out.ContentType, out.SizeBytes, in.EntryID, out.URL), nil
		})

	addTool(s, "save_dashboard", "Create or replace a dashboard",
		"Creates a dashboard, or replaces the dashboard with the given id (name, description and all views). Views are list, table, metric or breakdown panels over a filter. Needs a write-scope token and the editor role.",
		false, func(ctx context.Context, a core.Actor, in saveDashboardIn) (dashboardOut, string, error) {
			col, err := svc.ResolveCollection(ctx, a, in.Collection)
			if err != nil {
				return dashboardOut{}, "", err
			}
			views := make([]core.View, len(in.Views))
			for i, v := range in.Views {
				views[i] = v.toCore()
			}
			d, err := svc.SaveDashboard(ctx, a, col.ID, core.SaveDashboardInput{ID: in.ID, Name: in.Name,
				Description: in.Description, Views: views})
			if err != nil {
				return dashboardOut{}, "", err
			}
			return dashboardView(*d), fmt.Sprintf("Saved dashboard %q (%s) with %d view(s) in %s.", d.Name, d.ID, len(d.Views), col.Slug), nil
		})
}
