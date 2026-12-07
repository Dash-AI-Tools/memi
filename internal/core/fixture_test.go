package core

import (
	"context"
	"testing"
	"time"
)

// fixture is a shared collection "Casa" (Europe/Madrid, EUR) with owner Ana
// and editor Luis, plus an outsider Eve.
type fixture struct {
	t        *testing.T
	s        *Service
	ctx      context.Context
	ana      Actor
	luis     Actor
	eve      Actor
	anaUser  *User
	luisUser *User
	casa     *Collection
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	s := newTestService(t)
	ctx := context.Background()
	anaU, ana := newUser(t, s, "Ana")
	luisU, luis := newUser(t, s, "Luis")
	_, eve := newUser(t, s, "Eve")
	casa, err := s.CreateCollection(ctx, ana, CreateCollectionInput{Name: "Casa"})
	mustOK(t, err)
	_, code, err := s.CreateInvite(ctx, ana, casa.ID, RoleEditor)
	mustOK(t, err)
	_, err = s.AcceptInvite(ctx, luis, code)
	mustOK(t, err)
	return &fixture{t: t, s: s, ctx: ctx, ana: ana, luis: luis, eve: eve, anaUser: anaU, luisUser: luisU, casa: casa}
}

// at pins the service clock to a local time in the collection timezone.
func (f *fixture) at(value string) {
	f.t.Helper()
	loc := f.casa.Location()
	tm, err := time.ParseInLocation("2006-01-02 15:04", value, loc)
	mustOK(f.t, err)
	f.s.now = func() time.Time { return tm }
}

func (f *fixture) add(actor Actor, in CreateEntryInput) *Entry {
	f.t.Helper()
	e, err := f.s.CreateEntry(f.ctx, actor, f.casa.ID, in)
	if err != nil {
		f.t.Fatalf("create entry %+v: %v", in, err)
	}
	return e
}

func (f *fixture) tokenActor(owner Actor, name string, scope Scope) Actor {
	f.t.Helper()
	_, secret, err := f.s.CreateToken(f.ctx, owner, CreateTokenInput{Name: name, Scope: scope})
	mustOK(f.t, err)
	a, err := f.s.AuthenticateToken(f.ctx, secret)
	mustOK(f.t, err)
	return a
}

func fieldErr(t *testing.T, err error, key string) string {
	t.Helper()
	e, ok := AsError(err)
	if !ok || e.Kind != Validation {
		t.Fatalf("want validation error, got %v", err)
	}
	if e.Fields[key] == "" {
		t.Fatalf("want field error for %q, got %v", key, e)
	}
	return e.Fields[key]
}
