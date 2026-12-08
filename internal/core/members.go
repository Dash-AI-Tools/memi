package core

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// Member is a user's membership in a collection.
type Member struct {
	UserID   string    `json:"user_id"`
	Name     string    `json:"name"`
	Email    string    `json:"email"`
	Role     Role      `json:"role"`
	JoinedAt time.Time `json:"joined_at"`
}

// ListMembers lists a collection's members (any member may call it).
func (s *Service) ListMembers(ctx context.Context, actor Actor, collectionID string) ([]Member, error) {
	if _, err := s.Authorize(ctx, actor, collectionID, RoleViewer); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT u.id, u.name, u.email, m.role, m.joined_at
		FROM collection_members m JOIN users u ON u.id = m.user_id
		WHERE m.collection_id = $1
		ORDER BY (m.role = 'owner') DESC, m.joined_at, u.id`, collectionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Member{}
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.UserID, &m.Name, &m.Email, &m.Role, &m.JoinedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

var errLastOwner = func() error {
	return NewError(Conflict, "this collection needs at least one owner: promote another member to owner first")
}

// lockedRole locks the collection's owner rows and returns userID's role in
// it and the number of owners, so last-owner checks are race free.
func lockedRole(ctx context.Context, tx pgx.Tx, collectionID, userID string) (role Role, owners int, err error) {
	rows, err := tx.Query(ctx, `
		SELECT user_id::text, role FROM collection_members WHERE collection_id = $1 FOR UPDATE`, collectionID)
	if err != nil {
		return "", 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var uid string
		var r Role
		if err := rows.Scan(&uid, &r); err != nil {
			return "", 0, err
		}
		if r == RoleOwner {
			owners++
		}
		if uid == userID {
			role = r
		}
	}
	return role, owners, rows.Err()
}

// SetMemberRole changes a member's role (owners only). The last owner cannot
// be demoted.
func (s *Service) SetMemberRole(ctx context.Context, actor Actor, collectionID, userID string, role Role) error {
	if role.rank() == 0 {
		return NewValidation("invalid input", map[string]string{"role": "must be owner, editor or viewer"})
	}
	if _, err := s.Authorize(ctx, actor, collectionID, RoleOwner); err != nil {
		return err
	}
	if !ValidUUID(userID) {
		return NewError(NotFound, "member not found")
	}
	c, _ := s.Authorize(ctx, actor, collectionID, RoleOwner)
	if c.IsPersonal && role != RoleOwner {
		return NewError(Forbidden, "a personal collection is private to its owner")
	}
	return s.inTx(ctx, func(tx pgx.Tx) error {
		cur, owners, err := lockedRole(ctx, tx, collectionID, userID)
		if err != nil {
			return err
		}
		if cur == "" {
			return NewError(NotFound, "member not found")
		}
		if cur == RoleOwner && role != RoleOwner && owners <= 1 {
			return errLastOwner()
		}
		_, err = tx.Exec(ctx, `UPDATE collection_members SET role = $3 WHERE collection_id = $1 AND user_id = $2`, collectionID, userID, string(role))
		return err
	})
}

// RemoveMember removes another member (owners only). Use LeaveCollection to
// remove yourself. Entries the member authored keep their attribution.
func (s *Service) RemoveMember(ctx context.Context, actor Actor, collectionID, userID string) error {
	if _, err := s.Authorize(ctx, actor, collectionID, RoleOwner); err != nil {
		return err
	}
	if userID == actor.UserID {
		return NewError(Validation, "to remove yourself use leave instead")
	}
	return s.removeMember(ctx, collectionID, userID)
}

// LeaveCollection removes the actor from a shared collection. The last owner
// cannot leave, and personal collections cannot be left.
func (s *Service) LeaveCollection(ctx context.Context, actor Actor, collectionID string) error {
	c, err := s.Authorize(ctx, actor, collectionID, RoleViewer)
	if err != nil {
		return err
	}
	if err := actor.requireWrite(); err != nil {
		return err
	}
	if c.IsPersonal {
		return NewError(Forbidden, "you cannot leave your personal collection")
	}
	return s.removeMember(ctx, collectionID, actor.UserID)
}

func (s *Service) removeMember(ctx context.Context, collectionID, userID string) error {
	if !ValidUUID(userID) {
		return NewError(NotFound, "member not found")
	}
	return s.inTx(ctx, func(tx pgx.Tx) error {
		cur, owners, err := lockedRole(ctx, tx, collectionID, userID)
		if err != nil {
			return err
		}
		if cur == "" {
			return NewError(NotFound, "member not found")
		}
		if cur == RoleOwner && owners <= 1 {
			return errLastOwner()
		}
		if _, err := tx.Exec(ctx, `DELETE FROM collection_members WHERE collection_id = $1 AND user_id = $2`, collectionID, userID); err != nil {
			return err
		}
		// A token whose default collection was just lost falls back to personal.
		if _, err := tx.Exec(ctx, `UPDATE api_tokens SET default_collection_id = NULL WHERE user_id = $2 AND default_collection_id = $1`, collectionID, userID); err != nil {
			return err
		}
		// The former member and their agents stop being assignees here.
		_, err = tx.Exec(ctx, `
			DELETE FROM entry_assignees a USING entries e
			WHERE a.entry_id = e.id AND e.collection_id = $1
			AND (a.user_id = $2 OR a.token_id IN (SELECT id FROM api_tokens WHERE user_id = $2))`, collectionID, userID)
		return err
	})
}
