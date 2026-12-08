package core

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	tokenPrefix    = "memi_"
	tokenSecretLen = 52 // 32 bytes in unpadded base32
	maxTokenName   = 100
)

// Token describes an API token. The secret is never part of it.
type Token struct {
	ID                  string     `json:"id"`
	Name                string     `json:"name"`
	Prefix              string     `json:"prefix"` // first characters of the secret, for display
	Scope               Scope      `json:"scope"`
	DefaultCollectionID string     `json:"default_collection_id,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	LastUsedAt          *time.Time `json:"last_used_at,omitempty"`
}

// CreateTokenInput is the data for a new API token.
type CreateTokenInput struct {
	Name  string
	Scope Scope
	// DefaultCollection optionally references a collection (id, slug or name)
	// the actor belongs to; agents' writes go there when they name none.
	DefaultCollection string
}

// CreateToken makes a token for the actor and returns it with the secret,
// which is shown exactly once. Only browser sessions may create tokens.
func (s *Service) CreateToken(ctx context.Context, actor Actor, in CreateTokenInput) (*Token, string, error) {
	if err := actor.requireWrite(); err != nil {
		return nil, "", err
	}
	if actor.TokenID != "" {
		return nil, "", NewError(Forbidden, "API tokens can only be created from the web app, not with another token")
	}
	name := strings.TrimSpace(in.Name)
	fields := map[string]string{}
	if name == "" {
		fields["name"] = "is required, e.g. \"Claude on laptop\""
	} else if len(name) > maxTokenName {
		fields["name"] = "must be at most 100 characters"
	}
	if in.Scope == "" {
		in.Scope = ScopeWrite
	}
	if in.Scope != ScopeRead && in.Scope != ScopeWrite {
		fields["scope"] = "must be \"read\" or \"write\""
	}
	if len(fields) > 0 {
		return nil, "", NewValidation("invalid input", fields)
	}
	var defaultID *string
	if strings.TrimSpace(in.DefaultCollection) != "" {
		c, err := s.GetCollection(ctx, actor, in.DefaultCollection)
		if err != nil {
			return nil, "", err
		}
		defaultID = &c.ID
	}
	secret := tokenPrefix + newBase32Secret(32)
	t := &Token{Name: name, Scope: in.Scope, Prefix: secret[:12]}
	if defaultID != nil {
		t.DefaultCollectionID = *defaultID
	}
	err := s.pool.QueryRow(ctx, `
		INSERT INTO api_tokens (user_id, name, prefix, secret_hash, scope, default_collection_id)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id, created_at`,
		actor.UserID, name, t.Prefix, hashSecret(secret), string(in.Scope), defaultID).Scan(&t.ID, &t.CreatedAt)
	if err != nil {
		return nil, "", err
	}
	return t, secret, nil
}

// ListTokens returns the actor's active (non-revoked) tokens, newest first.
func (s *Service) ListTokens(ctx context.Context, actor Actor) ([]Token, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, prefix, scope, coalesce(default_collection_id::text, ''), created_at, last_used_at
		FROM api_tokens WHERE user_id = $1 AND revoked_at IS NULL ORDER BY created_at DESC, id`, actor.UserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Token{}
	for rows.Next() {
		var t Token
		if err := rows.Scan(&t.ID, &t.Name, &t.Prefix, &t.Scope, &t.DefaultCollectionID, &t.CreatedAt, &t.LastUsedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// RevokeToken revokes one of the actor's tokens and removes it from every
// assignee set. Other users' tokens are NotFound.
func (s *Service) RevokeToken(ctx context.Context, actor Actor, tokenID string) error {
	if err := actor.requireWrite(); err != nil {
		return err
	}
	if !ValidUUID(tokenID) {
		return NewError(NotFound, "token not found")
	}
	return s.inTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE api_tokens SET revoked_at = now() WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL`, tokenID, actor.UserID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return NewError(NotFound, "token not found")
		}
		// A revoked agent can no longer act, so it stops being an assignee.
		_, err = tx.Exec(ctx, `DELETE FROM entry_assignees WHERE token_id = $1`, tokenID)
		return err
	})
}

func wellFormedToken(secret string) bool {
	if len(secret) != len(tokenPrefix)+tokenSecretLen || !strings.HasPrefix(secret, tokenPrefix) {
		return false
	}
	for _, c := range secret[len(tokenPrefix):] {
		if !(c >= 'a' && c <= 'z' || c >= '2' && c <= '7') {
			return false
		}
	}
	return true
}

// AuthenticateToken resolves a bearer secret to an Actor. Malformed, unknown
// and revoked tokens are Unauthorized. last_used_at is refreshed at most once
// a minute.
func (s *Service) AuthenticateToken(ctx context.Context, secret string) (Actor, error) {
	invalid := NewError(Unauthorized, "invalid or revoked API token; create a new token in the Memi web app")
	if !wellFormedToken(secret) {
		return Actor{}, invalid
	}
	a := Actor{}
	err := s.pool.QueryRow(ctx, `
		SELECT id, user_id, name, scope FROM api_tokens WHERE secret_hash = $1 AND revoked_at IS NULL`, hashSecret(secret)).
		Scan(&a.TokenID, &a.UserID, &a.TokenName, &a.Scope)
	if errors.Is(err, pgx.ErrNoRows) {
		return Actor{}, invalid
	}
	if err != nil {
		return Actor{}, err
	}
	_, _ = s.pool.Exec(ctx, `
		UPDATE api_tokens SET last_used_at = now()
		WHERE id = $1 AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute')`, a.TokenID)
	return a, nil
}

// AgentProgress is how far a user has got connecting their first agent. It is
// derived from existing data: tokens, their last use and entries saved
// through them.
type AgentProgress struct {
	HasToken  bool `json:"has_token"`
	Connected bool `json:"connected"` // an active token has been used
	// FirstMemory is the earliest entry saved through one of the user's
	// tokens in a collection they still belong to; nil until there is one.
	FirstMemory *AgentMemory `json:"first_memory,omitempty"`
}

// AgentMemory points at an entry an agent saved.
type AgentMemory struct {
	EntryID        string `json:"entry_id"`
	Title          string `json:"title"`
	TypeName       string `json:"type_name"`
	CollectionSlug string `json:"collection_slug"`
	Via            string `json:"via"`
}

// AgentProgress reports the actor's first-agent progress.
func (s *Service) AgentProgress(ctx context.Context, actor Actor) (*AgentProgress, error) {
	p := &AgentProgress{}
	err := s.pool.QueryRow(ctx, `
		SELECT
			EXISTS (SELECT 1 FROM api_tokens WHERE user_id = $1 AND revoked_at IS NULL),
			EXISTS (SELECT 1 FROM api_tokens WHERE user_id = $1 AND revoked_at IS NULL AND last_used_at IS NOT NULL)`,
		actor.UserID).Scan(&p.HasToken, &p.Connected)
	if err != nil {
		return nil, err
	}
	var m AgentMemory
	err = s.pool.QueryRow(ctx, `
		SELECT e.id, e.title, t.name, c.slug, e.created_via
		FROM entries e
		JOIN api_tokens k ON k.id = e.token_id AND k.user_id = $1
		JOIN collection_members cm ON cm.collection_id = e.collection_id AND cm.user_id = $1
		JOIN collections c ON c.id = e.collection_id
		JOIN entry_types t ON t.id = e.type_id
		ORDER BY e.created_at, e.id
		LIMIT 1`, actor.UserID).Scan(&m.EntryID, &m.Title, &m.TypeName, &m.CollectionSlug, &m.Via)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return nil, err
	default:
		p.FirstMemory = &m
	}
	return p, nil
}
