package core

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// SessionTTL is how long a browser session stays valid.
const SessionTTL = 30 * 24 * time.Hour

// CreateSession starts a browser session for the user and returns the secret
// to put in the cookie (only its SHA-256 is stored).
func (s *Service) CreateSession(ctx context.Context, userID string) (secret string, expires time.Time, err error) {
	secret = newBase64Secret(32)
	expires = time.Now().Add(SessionTTL).UTC().Truncate(time.Second)
	_, _ = s.pool.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1 AND expires_at < now()`, userID)
	_, err = s.pool.Exec(ctx, `INSERT INTO sessions (id_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		hashSecret(secret), userID, expires)
	return secret, expires, err
}

// AuthenticateSession resolves a session cookie value to an Actor and the user.
// Unknown, expired or deleted sessions are Unauthorized.
func (s *Service) AuthenticateSession(ctx context.Context, secret string) (Actor, *User, error) {
	if secret == "" || len(secret) > 128 {
		return Actor{}, nil, NewError(Unauthorized, "not signed in")
	}
	u := &User{}
	err := s.pool.QueryRow(ctx, `
		SELECT u.id, u.email, u.name, u.created_at
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.id_hash = $1 AND s.expires_at > now()`, hashSecret(secret)).
		Scan(&u.ID, &u.Email, &u.Name, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Actor{}, nil, NewError(Unauthorized, "not signed in")
	}
	if err != nil {
		return Actor{}, nil, err
	}
	return Actor{UserID: u.ID, Scope: ScopeWrite}, u, nil
}

// DeleteSession ends a session (logout). Unknown secrets are ignored.
func (s *Service) DeleteSession(ctx context.Context, secret string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE id_hash = $1`, hashSecret(secret))
	return err
}
