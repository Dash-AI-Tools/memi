// Package mcpserver exposes Memi's domain layer as Model Context Protocol
// tools over the Streamable HTTP transport. It is a thin adapter: it decodes
// tool arguments, calls internal/core (which owns all validation and
// authorization) and encodes the result.
package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Dash-AI-Tools/memi/internal/core"
	"github.com/Dash-AI-Tools/memi/internal/server"
)

const actorKey = "actor"

// instructions is sent to every client on initialize.
const instructions = `Memi is a shared memory for people and AI agents. Everything you save is stored in a collection (a household, team or personal space) that its members, human and AI, read and write together, so what you remember here is visible to them and what they remember is available to you.

Memories are typed entries. Each collection defines its own entry types (for example note, event, expense, task, reminder), and each type has typed fields such as amount, category or due date.

Before writing anything:
1. Call whoami to learn who you act for, your token scope (read or write), your default collection and the collections you can use.
2. Call list_types to see the type keys and their fields for the target collection.

If none of your collections fits the work (for example a new project or household), create one with create_collection: you become its owner, it starts with the default types and an Overview dashboard, and save_type adds more. Your default collection does not change, so pass the new collection's slug explicitly.

When saving with remember:
- Pick the most specific type that fits. If none fits, use save_type to define one (editors only) or fall back to a note.
- Put the type's attributes in data, using the field keys from list_types (for example data: {"amount": 23.1, "category": "health"}). Required fields must be present; select fields only accept their listed options.
- Use tags for free-form topics (for example "health", "trip-2026") and use title and body for the human-readable description.
- Money amounts are plain numbers in the collection currency (shown by whoami and list_types); do not put currency symbols in data.
- Dates are YYYY-MM-DD or RFC 3339 datetimes. The date parameter sets the type's date field.
- Attach photos, receipts and documents to an entry with attach_file (base64 content); get_entry lists them with download URLs that need your token.
- Search before creating, to avoid duplicates; update_entry an existing entry instead of adding a near-copy.

Working on an existing entry:
- To record progress, a decision or a follow-up, use annotate: it appends a note attributed to you and keeps the entry and earlier notes intact. get_entry shows every note.
- Entries can be assigned to people and agents with assignees (on remember or update_entry): "me", a member name or email, or "agent:<token name>" ("agent:me" is you). list_collections shows each collection's members and agents. Search with assignee "agent:me" to find work assigned to you.

To answer questions, use search for finding entries and aggregate for totals, counts and breakdowns (for example spending per category this month); dashboards (list_dashboards, get_dashboard) hold curated overviews. Omit the collection parameter to use the default collection.

Tool errors explain what to fix (valid type keys, valid options, missing fields): read the message and retry with corrected arguments.`

// New returns the bearer-protected Streamable HTTP handler for the MCP
// endpoint. Every request must carry "Authorization: Bearer <api token>";
// tools run as the token's owner with the token's scope.
func New(svc *core.Service, version string) http.Handler {
	if version == "" {
		version = "dev"
	}
	srv := mcp.NewServer(&mcp.Implementation{Name: "memi", Title: "Memi", Version: version},
		&mcp.ServerOptions{Instructions: instructions})
	registerTools(srv, svc)

	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, &mcp.StreamableHTTPOptions{
		// Stateless: no server-side session to lose on restart or when
		// scaled behind a proxy; every request is authenticated anyway.
		Stateless: true,
		// The bearer token already protects against DNS rebinding, and
		// reverse proxies commonly reach us via localhost with a public Host.
		DisableLocalhostProtection: true,
	})
	verify := func(ctx context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
		actor, err := svc.AuthenticateToken(ctx, token)
		if err != nil {
			if core.IsKind(err, core.Unauthorized) {
				return nil, fmt.Errorf("%w: %s", auth.ErrInvalidToken, err.Error())
			}
			return nil, err
		}
		return &auth.TokenInfo{
			Scopes:     []string{string(actor.Scope)},
			Expiration: time.Now().Add(time.Hour),
			UserID:     actor.UserID,
			Extra:      map[string]any{actorKey: actor},
		}, nil
	}
	protected := auth.RequireBearerToken(verify, nil)(handler)

	// Bound request bodies: base64 attachments dominate (4/3 overhead).
	maxBody := int64(32 << 20)
	if m := svc.Config().MaxUploadBytes; m > 0 {
		maxBody = m*2 + (1 << 20)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := server.BearerToken(r); !ok {
			// The SDK sends no challenge when the header is absent.
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "missing API token: send the header \"Authorization: Bearer memi_...\"", http.StatusUnauthorized)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		protected.ServeHTTP(w, r)
	})
}

// actorFrom reads the authenticated actor stored by the verifier.
func actorFrom(req *mcp.CallToolRequest) (core.Actor, error) {
	if req != nil && req.Extra != nil && req.Extra.TokenInfo != nil {
		if a, ok := req.Extra.TokenInfo.Extra[actorKey].(core.Actor); ok {
			return a, nil
		}
	}
	return core.Actor{}, errors.New("not authenticated: send the header \"Authorization: Bearer memi_...\"")
}

// toolError converts a domain error into the message the agent sees. Core
// errors are written to be acted on; anything else is logged and hidden.
func toolError(tool string, err error) error {
	if ce, ok := core.AsError(err); ok {
		return ce
	}
	slog.Error("mcp tool failed", "tool", tool, "err", err)
	return errors.New("internal error: the request could not be completed; try again, and if it keeps failing tell the Memi administrator")
}

// addTool registers a tool whose handler receives the authenticated actor and
// returns the structured output plus a concise text rendering.
func addTool[In, Out any](s *mcp.Server, name, title, description string, readOnly bool,
	fn func(ctx context.Context, actor core.Actor, in In) (Out, string, error)) {
	f := false
	ann := &mcp.ToolAnnotations{Title: title, ReadOnlyHint: readOnly, OpenWorldHint: &f}
	if !readOnly {
		ann.DestructiveHint = &f
	}
	mcp.AddTool(s, &mcp.Tool{Name: name, Title: title, Description: description, Annotations: ann},
		func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
			var zero Out
			actor, err := actorFrom(req)
			if err != nil {
				return nil, zero, err
			}
			out, text, err := fn(ctx, actor, in)
			if err != nil {
				return nil, zero, toolError(name, err)
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, out, nil
		})
}
