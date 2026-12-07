package core

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Dash-AI-Tools/memi/internal/testdb"
)

var userSeq atomic.Int64

// newTestService returns a service over a fresh migrated database (skips
// without MEMI_TEST_DATABASE_URL). Hashing uses the cheapest bcrypt cost.
func newTestService(t *testing.T) *Service {
	t.Helper()
	pool, _ := testdb.New(t)
	return NewService(pool, Config{
		DefaultTimezone: "Europe/Madrid", DefaultCurrency: "EUR", MaxUploadBytes: 10 << 20,
		BaseURL: "http://memi.test", AllowSignup: true, BcryptCost: 4,
	})
}

const testPassword = "correct horse battery"

// newUser registers a user and returns it with a browser-session actor.
func newUser(t *testing.T, s *Service, name string) (*User, Actor) {
	t.Helper()
	email := fmt.Sprintf("%s%d@example.com", strings.ToLower(name), userSeq.Add(1))
	u, err := s.Register(context.Background(), RegisterInput{Name: name, Email: email, Password: testPassword})
	if err != nil {
		t.Fatalf("register %s: %v", name, err)
	}
	return u, Actor{UserID: u.ID, Scope: ScopeWrite}
}

func mustKind(t *testing.T, err error, kind Kind) {
	t.Helper()
	if !IsKind(err, kind) {
		t.Fatalf("want error kind %s, got %v", kind, err)
	}
}

func mustOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
