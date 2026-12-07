package core

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestTokenLifecycle(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	u, actor := newUser(t, s, "Ana")
	casa, err := s.CreateCollection(ctx, actor, CreateCollectionInput{Name: "Casa"})
	mustOK(t, err)

	tok, secret, err := s.CreateToken(ctx, actor, CreateTokenInput{Name: "Claude on laptop", Scope: ScopeWrite, DefaultCollection: "casa"})
	mustOK(t, err)
	if !strings.HasPrefix(secret, "memi_") || len(secret) != 57 || tok.Prefix != secret[:12] || tok.DefaultCollectionID != casa.ID {
		t.Fatalf("token %+v secret %q", tok, secret)
	}
	var n int
	mustOK(t, s.pool.QueryRow(ctx, `SELECT count(*) FROM api_tokens WHERE secret_hash = $1`, hashSecret(secret)).Scan(&n))
	if n != 1 {
		t.Fatal("hash must be stored")
	}
	mustOK(t, s.pool.QueryRow(ctx, `SELECT count(*) FROM api_tokens WHERE prefix || '' = $1 AND secret_hash = $2`, secret, []byte(secret)).Scan(&n))
	if n != 0 {
		t.Fatal("secret must not be stored")
	}

	list, err := s.ListTokens(ctx, actor)
	mustOK(t, err)
	if len(list) != 1 || list[0].Name != "Claude on laptop" || list[0].LastUsedAt != nil {
		t.Fatalf("list %+v", list)
	}

	a, err := s.AuthenticateToken(ctx, secret)
	mustOK(t, err)
	if a.UserID != u.ID || a.TokenID != tok.ID || a.TokenName != "Claude on laptop" || a.Scope != ScopeWrite {
		t.Fatalf("actor %+v", a)
	}
	if a.Via() != "Claude on laptop" || actor.Via() != "web" {
		t.Fatal("Via")
	}
	list, _ = s.ListTokens(ctx, actor)
	if list[0].LastUsedAt == nil {
		t.Fatal("last_used_at must be set")
	}

	// throttled: a second call within a minute does not move last_used_at
	first := *list[0].LastUsedAt
	time.Sleep(20 * time.Millisecond)
	_, err = s.AuthenticateToken(ctx, secret)
	mustOK(t, err)
	list, _ = s.ListTokens(ctx, actor)
	if !list[0].LastUsedAt.Equal(first) {
		t.Fatal("last_used_at must be throttled to once a minute")
	}
	_, err = s.pool.Exec(ctx, `UPDATE api_tokens SET last_used_at = now() - interval '2 minutes'`)
	mustOK(t, err)
	_, _ = s.AuthenticateToken(ctx, secret)
	list, _ = s.ListTokens(ctx, actor)
	if !list[0].LastUsedAt.After(first.Add(-time.Minute)) || time.Since(*list[0].LastUsedAt) > time.Minute {
		t.Fatal("last_used_at should refresh after a minute")
	}

	// default collection resolution for the token actor
	c, err := s.ResolveCollection(ctx, a, "")
	mustOK(t, err)
	if c.ID != casa.ID {
		t.Fatalf("token default collection: got %s", c.Name)
	}

	// revoke
	mustOK(t, s.RevokeToken(ctx, actor, tok.ID))
	_, err = s.AuthenticateToken(ctx, secret)
	mustKind(t, err, Unauthorized)
	list, _ = s.ListTokens(ctx, actor)
	if len(list) != 0 {
		t.Fatal("revoked tokens must not be listed")
	}
	mustKind(t, s.RevokeToken(ctx, actor, tok.ID), NotFound)
	mustKind(t, s.RevokeToken(ctx, actor, "bad-id"), NotFound)
}

func TestTokenInvalidInputs(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	_, actor := newUser(t, s, "Ana")
	_, other := newUser(t, s, "Luis")

	for _, bad := range []string{"", "memi_", "memi_short", "bearer", "memi_" + strings.Repeat("a", 52), "memi_" + strings.Repeat("A", 52), "memi_" + strings.Repeat("1", 52), "x" + strings.Repeat("a", 56)} {
		_, err := s.AuthenticateToken(ctx, bad)
		mustKind(t, err, Unauthorized)
	}
	_, _, err := s.CreateToken(ctx, actor, CreateTokenInput{Name: "", Scope: ScopeWrite})
	mustKind(t, err, Validation)
	_, _, err = s.CreateToken(ctx, actor, CreateTokenInput{Name: "x", Scope: "admin"})
	mustKind(t, err, Validation)
	_, _, err = s.CreateToken(ctx, actor, CreateTokenInput{Name: "x", Scope: ScopeRead, DefaultCollection: "not-mine"})
	mustKind(t, err, NotFound)

	// tokens of another user cannot be revoked
	tok, _, err := s.CreateToken(ctx, actor, CreateTokenInput{Name: "mine"})
	mustOK(t, err)
	mustKind(t, s.RevokeToken(ctx, other, tok.ID), NotFound)
	// a token cannot mint tokens
	_, _, err = s.CreateToken(ctx, Actor{UserID: actor.UserID, TokenID: tok.ID, Scope: ScopeWrite}, CreateTokenInput{Name: "child"})
	mustKind(t, err, Forbidden)
}

func TestReadScopeRefusedOnWrites(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	_, actor := newUser(t, s, "Ana")
	casa, err := s.CreateCollection(ctx, actor, CreateCollectionInput{Name: "Casa"})
	mustOK(t, err)
	_, secret, err := s.CreateToken(ctx, actor, CreateTokenInput{Name: "ro", Scope: ScopeRead})
	mustOK(t, err)
	ro, err := s.AuthenticateToken(ctx, secret)
	mustOK(t, err)
	if ro.Scope != ScopeRead {
		t.Fatal("scope")
	}

	_, err = s.CreateCollection(ctx, ro, CreateCollectionInput{Name: "Nope"})
	mustKind(t, err, Forbidden)
	_, err = s.UpdateCollection(ctx, ro, casa.ID, UpdateCollectionInput{Name: ptr("x")})
	mustKind(t, err, Forbidden)
	mustKind(t, s.DeleteCollection(ctx, ro, casa.ID, "Casa"), Forbidden)
	_, _, err = s.CreateInvite(ctx, ro, casa.ID, RoleEditor)
	mustKind(t, err, Forbidden)
	mustKind(t, s.LeaveCollection(ctx, ro, casa.ID), Forbidden)
	_, err = s.Authorize(ctx, ro, casa.ID, RoleEditor)
	mustKind(t, err, Forbidden)
	// Scope check precedes membership check: even a non-member id yields Forbidden, not NotFound.
	_, err = s.Authorize(ctx, ro, "00000000-0000-0000-0000-000000000000", RoleEditor)
	mustKind(t, err, Forbidden)
	// reads still work
	_, err = s.Authorize(ctx, ro, casa.ID, RoleViewer)
	mustOK(t, err)
	if n, _ := s.ListCollections(ctx, ro); len(n) != 2 {
		t.Fatal("read token can list collections")
	}
	c, _ := s.GetCollection(ctx, actor, "casa")
	if c.Name != "Casa" {
		t.Fatalf("collection modified: %s", c.Name)
	}
}

func ptr[T any](v T) *T { return &v }
