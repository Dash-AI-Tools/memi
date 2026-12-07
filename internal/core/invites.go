package core

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// InviteTTL is how long an invite link stays valid.
const InviteTTL = 7 * 24 * time.Hour

// Invite is a pending (or used/revoked) invitation. The code is never
// recoverable after creation.
type Invite struct {
	ID        string     `json:"id"`
	Role      Role       `json:"role"`
	CreatedBy string     `json:"created_by,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt time.Time  `json:"expires_at"`
	UsedAt    *time.Time `json:"used_at,omitempty"`
}

// InvitePreview is what a visitor may see about an invite before joining.
type InvitePreview struct {
	CollectionName string    `json:"collection_name"`
	Role           Role      `json:"role"`
	InvitedBy      string    `json:"invited_by"`
	ExpiresAt      time.Time `json:"expires_at"`
}

func invalidInvite() error {
	return NewError(NotFound, "this invite is invalid: it may have expired, been used already, or been revoked; ask the collection owner for a new link")
}

// InviteURL builds the shareable link for an invite code.
func (s *Service) InviteURL(code string) string {
	return strings.TrimRight(s.cfg.BaseURL, "/") + "/invite/" + code
}

// CreateInvite creates a single-use invite (owners only; shared collections
// only). The returned code is shown once; the database keeps only its hash.
func (s *Service) CreateInvite(ctx context.Context, actor Actor, collectionID string, role Role) (*Invite, string, error) {
	c, err := s.Authorize(ctx, actor, collectionID, RoleOwner)
	if err != nil {
		return nil, "", err
	}
	if c.IsPersonal {
		return nil, "", NewError(Forbidden, "personal collections are private and cannot be shared; create a shared collection and invite people there")
	}
	if role != RoleEditor && role != RoleViewer {
		return nil, "", NewValidation("invalid input", map[string]string{"role": "invites can grant editor or viewer"})
	}
	code := newBase64Secret(24)
	inv := &Invite{Role: role, CreatedBy: actor.UserID}
	err = s.pool.QueryRow(ctx, `
		INSERT INTO invites (collection_id, code_hash, role, created_by, expires_at)
		VALUES ($1, $2, $3, $4, now() + interval '7 days') RETURNING id, created_at, expires_at`,
		collectionID, hashSecret(code), string(role), actor.UserID).Scan(&inv.ID, &inv.CreatedAt, &inv.ExpiresAt)
	if err != nil {
		return nil, "", err
	}
	return inv, code, nil
}

// ListInvites lists the collection's pending invites (owners only).
func (s *Service) ListInvites(ctx context.Context, actor Actor, collectionID string) ([]Invite, error) {
	if _, err := s.Authorize(ctx, actor, collectionID, RoleOwner); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, role, coalesce(created_by::text, ''), created_at, expires_at FROM invites
		WHERE collection_id = $1 AND used_at IS NULL AND revoked_at IS NULL AND expires_at > now()
		ORDER BY created_at DESC, id`, collectionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Invite{}
	for rows.Next() {
		var i Invite
		if err := rows.Scan(&i.ID, &i.Role, &i.CreatedBy, &i.CreatedAt, &i.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// RevokeInvite cancels a pending invite (owners only).
func (s *Service) RevokeInvite(ctx context.Context, actor Actor, collectionID, inviteID string) error {
	if _, err := s.Authorize(ctx, actor, collectionID, RoleOwner); err != nil {
		return err
	}
	if !ValidUUID(inviteID) {
		return NewError(NotFound, "invite not found")
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE invites SET revoked_at = now()
		WHERE id = $1 AND collection_id = $2 AND used_at IS NULL AND revoked_at IS NULL`, inviteID, collectionID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NewError(NotFound, "invite not found")
	}
	return nil
}

// InviteInfo describes a valid invite code without consuming it. Invalid,
// expired, used or revoked codes are NotFound.
func (s *Service) InviteInfo(ctx context.Context, code string) (*InvitePreview, error) {
	p := &InvitePreview{}
	err := s.pool.QueryRow(ctx, `
		SELECT c.name, i.role, coalesce(u.name, ''), i.expires_at
		FROM invites i JOIN collections c ON c.id = i.collection_id LEFT JOIN users u ON u.id = i.created_by
		WHERE i.code_hash = $1 AND i.used_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > now()`,
		hashSecret(code)).Scan(&p.CollectionName, &p.Role, &p.InvitedBy, &p.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, invalidInvite()
	}
	return p, err
}

// AcceptInvite adds the actor to the invite's collection and consumes the
// invite. If the actor is already a member the invite is left untouched.
func (s *Service) AcceptInvite(ctx context.Context, actor Actor, code string) (*Collection, error) {
	if err := actor.requireWrite(); err != nil {
		return nil, err
	}
	var collectionID string
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var inviteID string
		var role Role
		err := tx.QueryRow(ctx, `
			SELECT id, collection_id, role FROM invites
			WHERE code_hash = $1 AND used_at IS NULL AND revoked_at IS NULL AND expires_at > now()
			FOR UPDATE`, hashSecret(code)).Scan(&inviteID, &collectionID, &role)
		if errors.Is(err, pgx.ErrNoRows) {
			return invalidInvite()
		}
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO collection_members (collection_id, user_id, role) VALUES ($1, $2, $3)
			ON CONFLICT DO NOTHING`, collectionID, actor.UserID, string(role))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return nil // already a member: keep the invite for someone else
		}
		_, err = tx.Exec(ctx, `UPDATE invites SET used_at = now(), used_by = $2 WHERE id = $1`, inviteID, actor.UserID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.Authorize(ctx, actor, collectionID, RoleViewer)
}
