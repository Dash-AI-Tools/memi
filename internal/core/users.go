package core

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

const (
	minPasswordLen = 10
	maxPasswordLen = 72 // bcrypt limit in bytes
	maxNameLen     = 100
	// maxLoginPasswordLen bounds login attempts: anything longer than a
	// storable password cannot be correct (bcrypt only reads 72 bytes).
	maxLoginPasswordLen = 1024
)

// User is an account.
type User struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

// RegisterInput is the data for creating an account.
type RegisterInput struct {
	Name     string
	Email    string
	Password string
	// InviteCode is an optional collection invite code. When open signup is
	// disabled a valid invite code is required to register.
	InviteCode string
}

func normalizeEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || !strings.Contains(email[strings.LastIndex(email, "@"):], ".") || len(email) > 254 {
		return "", NewValidation("invalid input", map[string]string{"email": "enter a valid email address such as name@example.com"})
	}
	return email, nil
}

func validatePassword(pw string) error {
	switch {
	case utf8.RuneCountInString(pw) < minPasswordLen:
		return NewValidation("invalid input", map[string]string{"password": "must be at least 10 characters"})
	case len(pw) > maxPasswordLen:
		return NewValidation("invalid input", map[string]string{"password": "must be at most 72 bytes"})
	}
	return nil
}

func validateDisplayName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", NewValidation("invalid input", map[string]string{"name": "is required"})
	}
	if utf8.RuneCountInString(name) > maxNameLen {
		return "", NewValidation("invalid input", map[string]string{"name": "must be at most 100 characters"})
	}
	return name, nil
}

// Register creates a user, their personal collection (with owner membership,
// default types and the Overview dashboard) in one transaction. It does not
// create a session; call CreateSession afterwards.
func (s *Service) Register(ctx context.Context, in RegisterInput) (*User, error) {
	fields := map[string]string{}
	name, err := validateDisplayName(in.Name)
	if e, ok := AsError(err); ok {
		fields["name"] = e.Fields["name"]
	}
	email, err := normalizeEmail(in.Email)
	if e, ok := AsError(err); ok {
		fields["email"] = e.Fields["email"]
	}
	if e, ok := AsError(validatePassword(in.Password)); ok {
		fields["password"] = e.Fields["password"]
	}
	if len(fields) > 0 {
		return nil, NewValidation("invalid input", fields)
	}
	if !s.cfg.AllowSignup {
		if in.InviteCode == "" {
			return nil, NewError(Forbidden, "signup is closed on this server: you need an invite link from a collection owner to create an account")
		}
		if _, err := s.InviteInfo(ctx, in.InviteCode); err != nil {
			return nil, NewError(Forbidden, "signup is closed on this server and this invite is not valid; ask the collection owner for a new invite link")
		}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), s.cfg.BcryptCost)
	if err != nil {
		return nil, err
	}

	u := &User{Email: email, Name: name}
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO users (email, name, password_hash) VALUES ($1, $2, $3)
			RETURNING id, created_at`, email, name, string(hash)).Scan(&u.ID, &u.CreatedAt); err != nil {
			return err
		}
		_, err := s.createCollectionTx(ctx, tx, u.ID, collectionParams{
			Name: name + "'s memory", SlugBase: name + " memory", Personal: true,
			Timezone: s.cfg.DefaultTimezone, Currency: s.cfg.DefaultCurrency,
		})
		return err
	})
	if isUniqueViolation(err) {
		return nil, NewValidation("that email is already registered", map[string]string{"email": "already registered; sign in instead"})
	}
	if err != nil {
		return nil, err
	}
	return u, nil
}

// dummyHash returns a hash at the service's configured cost so that Login
// spends the same time for unknown emails as for wrong passwords.
func (s *Service) dummyHash() []byte {
	s.dummyOnce.Do(func() {
		s.dummy, _ = bcrypt.GenerateFromPassword([]byte("memi-dummy-password"), s.cfg.BcryptCost)
	})
	return s.dummy
}

// Login verifies email and password. Unknown email and wrong password produce
// the same Unauthorized error.
func (s *Service) Login(ctx context.Context, email, password string) (*User, error) {
	invalid := NewError(Unauthorized, "invalid email or password")
	if len(email) > 254 || len(password) > maxLoginPasswordLen {
		return nil, invalid // cannot match; skip the database and bcrypt
	}
	u := &User{}
	var hash string
	err := s.pool.QueryRow(ctx, `
		SELECT id, email, name, created_at, password_hash FROM users WHERE lower(email) = lower($1)`,
		strings.TrimSpace(email)).Scan(&u.ID, &u.Email, &u.Name, &u.CreatedAt, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		_ = bcrypt.CompareHashAndPassword(s.dummyHash(), []byte(password))
		return nil, invalid
	}
	if err != nil {
		return nil, err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return nil, invalid
	}
	return u, nil
}

// GetUser loads a user by id; a malformed or unknown id is NotFound.
func (s *Service) GetUser(ctx context.Context, id string) (*User, error) {
	if !ValidUUID(id) {
		return nil, NewError(NotFound, "user not found")
	}
	u := &User{}
	err := s.pool.QueryRow(ctx, `SELECT id, email, name, created_at FROM users WHERE id = $1`, id).
		Scan(&u.ID, &u.Email, &u.Name, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NewError(NotFound, "user not found")
	}
	return u, err
}

// ChangeName updates the actor's display name.
func (s *Service) ChangeName(ctx context.Context, actor Actor, name string) (*User, error) {
	if err := actor.requireWrite(); err != nil {
		return nil, err
	}
	name, err := validateDisplayName(name)
	if err != nil {
		return nil, err
	}
	tag, err := s.pool.Exec(ctx, `UPDATE users SET name = $2, updated_at = now() WHERE id = $1`, actor.UserID, name)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, NewError(NotFound, "user not found")
	}
	return s.GetUser(ctx, actor.UserID)
}

// ChangePassword verifies the current password, stores the new one and ends
// all of the user's sessions except keepSession (the caller's own session
// secret; pass "" to end every session).
func (s *Service) ChangePassword(ctx context.Context, actor Actor, current, next, keepSession string) error {
	if err := actor.requireWrite(); err != nil {
		return err
	}
	if actor.TokenID != "" {
		return NewError(Forbidden, "passwords can only be changed from the web app, not with an API token")
	}
	if err := validatePassword(next); err != nil {
		return err
	}
	var hash string
	if err := s.pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1`, actor.UserID).Scan(&hash); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return NewError(NotFound, "user not found")
		}
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(current)) != nil {
		return NewValidation("invalid input", map[string]string{"current_password": "is incorrect"})
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(next), s.cfg.BcryptCost)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE users SET password_hash = $2, updated_at = now() WHERE id = $1`, actor.UserID, string(newHash)); err != nil {
			return err
		}
		var keep []byte
		if keepSession != "" {
			keep = hashSecret(keepSession)
		}
		_, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1 AND ($2::bytea IS NULL OR id_hash <> $2)`, actor.UserID, keep)
		return err
	})
}
