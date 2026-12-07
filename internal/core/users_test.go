package core

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestRegisterSuccess(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	u, err := s.Register(ctx, RegisterInput{Name: "Ana", Email: " Ana@Example.com ", Password: "twelve-chars"})
	mustOK(t, err)
	if u.Email != "ana@example.com" {
		t.Fatalf("email %q", u.Email)
	}
	actor := Actor{UserID: u.ID, Scope: ScopeWrite}
	cols, err := s.ListCollections(ctx, actor)
	mustOK(t, err)
	if len(cols) != 1 || !cols[0].IsPersonal || cols[0].Role != RoleOwner || cols[0].Name != "Ana's memory" || cols[0].Slug != "ana-memory" {
		t.Fatalf("personal collection: %+v", cols)
	}
	if cols[0].Timezone != "Europe/Madrid" || cols[0].Currency != "EUR" {
		t.Fatalf("defaults not applied: %+v", cols[0])
	}
	var types, dashboards int
	mustOK(t, s.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM entry_types WHERE collection_id=$1), (SELECT count(*) FROM dashboards WHERE collection_id=$1)`, cols[0].ID).Scan(&types, &dashboards))
	if types != 7 || dashboards != 1 {
		t.Fatalf("seeded %d types %d dashboards", types, dashboards)
	}
	// signed in: a session authenticates as the new user
	secret, _, err := s.CreateSession(ctx, u.ID)
	mustOK(t, err)
	a, got, err := s.AuthenticateSession(ctx, secret)
	mustOK(t, err)
	if a.UserID != u.ID || a.Scope != ScopeWrite || a.TokenID != "" || got.Name != "Ana" {
		t.Fatalf("session actor %+v", a)
	}
}

func TestRegisterValidationAndDuplicates(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	_, err := s.Register(ctx, RegisterInput{Name: "Ana", Email: "ana@example.com", Password: testPassword})
	mustOK(t, err)

	tests := []struct {
		name  string
		in    RegisterInput
		field string
	}{
		{"duplicate email other case", RegisterInput{Name: "Other", Email: "ANA@example.COM", Password: testPassword}, "email"},
		{"weak password", RegisterInput{Name: "B", Email: "b@example.com", Password: "short"}, "password"},
		{"nine char password", RegisterInput{Name: "B", Email: "b@example.com", Password: "123456789"}, "password"},
		{"password too long for bcrypt", RegisterInput{Name: "B", Email: "b@example.com", Password: strings.Repeat("x", 73)}, "password"},
		{"bad email", RegisterInput{Name: "B", Email: "not-an-email", Password: testPassword}, "email"},
		{"missing name", RegisterInput{Name: "  ", Email: "c@example.com", Password: testPassword}, "name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.Register(ctx, tt.in)
			mustKind(t, err, Validation)
			e, _ := AsError(err)
			if _, ok := e.Fields[tt.field]; !ok {
				t.Fatalf("expected field %s in %v", tt.field, e)
			}
		})
	}
	var n int
	mustOK(t, s.pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&n))
	if n != 1 {
		t.Fatalf("no account must be created on failure, have %d", n)
	}
	var cols int
	mustOK(t, s.pool.QueryRow(ctx, `SELECT count(*) FROM collections`).Scan(&cols))
	if cols != 1 {
		t.Fatalf("failed registration leaked collections: %d", cols)
	}
}

func TestRegisterClosedSignup(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	_, owner := newUser(t, s, "Ana")
	casa, err := s.CreateCollection(ctx, owner, CreateCollectionInput{Name: "Casa"})
	mustOK(t, err)
	_, code, err := s.CreateInvite(ctx, owner, casa.ID, RoleEditor)
	mustOK(t, err)

	s.cfg.AllowSignup = false
	_, err = s.Register(ctx, RegisterInput{Name: "Luis", Email: "luis@example.com", Password: testPassword})
	mustKind(t, err, Forbidden)
	if !strings.Contains(err.Error(), "invite") {
		t.Fatalf("message must explain an invite is needed: %v", err)
	}
	_, err = s.Register(ctx, RegisterInput{Name: "Luis", Email: "luis@example.com", Password: testPassword, InviteCode: "bogus"})
	mustKind(t, err, Forbidden)
	_, err = s.Register(ctx, RegisterInput{Name: "Luis", Email: "luis@example.com", Password: testPassword, InviteCode: code})
	mustOK(t, err)
}

func TestLoginAndSessions(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	u, err := s.Register(ctx, RegisterInput{Name: "Ana", Email: "ana@example.com", Password: testPassword})
	mustOK(t, err)

	got, err := s.Login(ctx, "ANA@example.com", testPassword)
	mustOK(t, err)
	if got.ID != u.ID {
		t.Fatal("wrong user")
	}
	_, e1 := s.Login(ctx, "ana@example.com", "wrong password!!")
	_, e2 := s.Login(ctx, "nobody@example.com", testPassword)
	mustKind(t, e1, Unauthorized)
	mustKind(t, e2, Unauthorized)
	if e1.Error() != e2.Error() || e1.Error() != "invalid email or password" {
		t.Fatalf("errors must be identical and generic: %q vs %q", e1, e2)
	}

	secret, exp, err := s.CreateSession(ctx, u.ID)
	mustOK(t, err)
	if d := time.Until(exp); d < 29*24*time.Hour || d > 31*24*time.Hour {
		t.Fatalf("session expiry %v", d)
	}
	// only the hash is stored
	var n int
	mustOK(t, s.pool.QueryRow(ctx, `SELECT count(*) FROM sessions WHERE id_hash = $1`, []byte(secret)).Scan(&n))
	if n != 0 {
		t.Fatal("raw secret must not be stored")
	}
	_, _, err = s.AuthenticateSession(ctx, secret)
	mustOK(t, err)

	mustOK(t, s.DeleteSession(ctx, secret))
	_, _, err = s.AuthenticateSession(ctx, secret)
	mustKind(t, err, Unauthorized)

	// expiry
	secret2, _, _ := s.CreateSession(ctx, u.ID)
	_, err = s.pool.Exec(ctx, `UPDATE sessions SET expires_at = now() - interval '1 second'`)
	mustOK(t, err)
	_, _, err = s.AuthenticateSession(ctx, secret2)
	mustKind(t, err, Unauthorized)
	_, _, err = s.AuthenticateSession(ctx, "")
	mustKind(t, err, Unauthorized)
}

func TestPasswordHashCostAndStorage(t *testing.T) {
	s := newTestService(t)
	s.cfg.BcryptCost = 12 // production default (NewService maps 0 -> 12)
	u, err := s.Register(context.Background(), RegisterInput{Name: "Ana", Email: "ana@example.com", Password: testPassword})
	mustOK(t, err)
	var hash string
	mustOK(t, s.pool.QueryRow(context.Background(), `SELECT password_hash FROM users WHERE id=$1`, u.ID).Scan(&hash))
	if !strings.HasPrefix(hash, "$2a$12$") && !strings.HasPrefix(hash, "$2b$12$") {
		t.Fatalf("expected bcrypt cost 12, got %q", hash[:7])
	}
	if NewService(nil, Config{}).cfg.BcryptCost != 12 {
		t.Fatal("default cost must be 12")
	}
}

func TestAccountChanges(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	u, actor := newUser(t, s, "Ana")
	cur, _, _ := s.CreateSession(ctx, u.ID)
	other, _, _ := s.CreateSession(ctx, u.ID)

	got, err := s.ChangeName(ctx, actor, "  Ana María ")
	mustOK(t, err)
	if got.Name != "Ana María" {
		t.Fatalf("name %q", got.Name)
	}
	_, err = s.ChangeName(ctx, actor, " ")
	mustKind(t, err, Validation)

	mustKind(t, s.ChangePassword(ctx, actor, "wrong", "a-new-password-1", cur), Validation)
	mustKind(t, s.ChangePassword(ctx, actor, testPassword, "short", cur), Validation)
	mustOK(t, s.ChangePassword(ctx, actor, testPassword, "a-new-password-1", cur))

	_, _, err = s.AuthenticateSession(ctx, cur)
	mustOK(t, err)
	_, _, err = s.AuthenticateSession(ctx, other)
	mustKind(t, err, Unauthorized)
	_, err = s.Login(ctx, u.Email, testPassword)
	mustKind(t, err, Unauthorized)
	_, err = s.Login(ctx, u.Email, "a-new-password-1")
	mustOK(t, err)

	// tokens cannot change passwords; read scope cannot change anything
	mustKind(t, s.ChangePassword(ctx, Actor{UserID: u.ID, TokenID: "x", Scope: ScopeWrite}, "a-new-password-1", "another-password-2", ""), Forbidden)
	_, err = s.ChangeName(ctx, Actor{UserID: u.ID, TokenID: "x", Scope: ScopeRead}, "Eve")
	mustKind(t, err, Forbidden)
}

func TestGetUserMalformedID(t *testing.T) {
	s := newTestService(t)
	_, err := s.GetUser(context.Background(), "nope")
	mustKind(t, err, NotFound)
}
