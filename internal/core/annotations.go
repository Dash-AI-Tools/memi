package core

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const (
	maxAnnotationLen       = 10000
	maxAnnotationsPerEntry = 200
)

// Annotation is a note appended to an entry by a person or an agent.
// Annotations are never edited; the author or an owner can delete one.
type Annotation struct {
	ID         string    `json:"id"`
	EntryID    string    `json:"entry_id"`
	Text       string    `json:"text"`
	CreatedBy  string    `json:"created_by,omitempty"`
	AuthorName string    `json:"author_name,omitempty"`
	CreatedVia string    `json:"created_via"` // token name, or "web"
	TokenID    string    `json:"token_id,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

const annotationSelect = `SELECT n.id, n.entry_id, n.body, coalesce(n.created_by::text, ''), coalesce(u.name, ''),
	n.created_via, coalesce(n.token_id::text, ''), n.created_at
	FROM entry_annotations n LEFT JOIN users u ON u.id = n.created_by`

func scanAnnotation(row pgx.Row) (*Annotation, error) {
	var a Annotation
	err := row.Scan(&a.ID, &a.EntryID, &a.Text, &a.CreatedBy, &a.AuthorName, &a.CreatedVia, &a.TokenID, &a.CreatedAt)
	return &a, err
}

// AddAnnotation appends a note to an entry (editor role). An entry holds at
// most 200 annotations of at most 10,000 characters each.
func (s *Service) AddAnnotation(ctx context.Context, actor Actor, entryID, text string) (*Annotation, error) {
	col, err := s.authorizeEntry(ctx, actor, entryID, RoleEditor)
	if err != nil {
		return nil, err
	}
	text = strings.TrimSpace(text)
	switch {
	case text == "":
		return nil, NewValidation("the note is empty", map[string]string{"text": "write the note"})
	case utf8.RuneCountInString(text) > maxAnnotationLen:
		msg := fmt.Sprintf("must be at most %d characters", maxAnnotationLen)
		return nil, NewValidation("the note is too long: "+msg, map[string]string{"text": msg})
	}
	var id string
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM entries WHERE id = $1 FOR UPDATE`, entryID); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM entry_annotations WHERE entry_id = $1`, entryID).Scan(&n); err != nil {
			return err
		}
		if n >= maxAnnotationsPerEntry {
			return NewValidation(fmt.Sprintf("an entry can have at most %d notes", maxAnnotationsPerEntry),
				map[string]string{"text": "this entry has reached the note limit; delete an old note first"})
		}
		return tx.QueryRow(ctx, `
			INSERT INTO entry_annotations (entry_id, collection_id, body, created_by, token_id, created_via)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
			entryID, col.ID, text, actor.UserID, nullIfEmpty(actor.TokenID), actor.Via()).Scan(&id)
	})
	if err != nil {
		return nil, err
	}
	return scanAnnotation(s.pool.QueryRow(ctx, annotationSelect+` WHERE n.id = $1`, id))
}

// ListAnnotations returns an entry's notes, oldest first (any member).
func (s *Service) ListAnnotations(ctx context.Context, actor Actor, entryID string) ([]Annotation, error) {
	if _, err := s.authorizeEntry(ctx, actor, entryID, RoleViewer); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, annotationSelect+` WHERE n.entry_id = $1 ORDER BY n.created_at, n.id`, entryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Annotation{}
	for rows.Next() {
		a, err := scanAnnotation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

// DeleteAnnotation removes a note. Only its author (through any of their
// tokens or the web) or an owner of the collection may delete it.
func (s *Service) DeleteAnnotation(ctx context.Context, actor Actor, id string) error {
	if err := actor.requireWrite(); err != nil {
		return err
	}
	notFound := NewError(NotFound, "note not found")
	if !ValidUUID(id) {
		return notFound
	}
	var cid, author string
	err := s.pool.QueryRow(ctx, `SELECT collection_id, coalesce(created_by::text, '') FROM entry_annotations WHERE id = $1`, id).Scan(&cid, &author)
	if errors.Is(err, pgx.ErrNoRows) {
		return notFound
	}
	if err != nil {
		return err
	}
	col, err := s.Authorize(ctx, actor, cid, RoleViewer)
	if IsKind(err, NotFound) {
		return notFound
	}
	if err != nil {
		return err
	}
	if author != actor.UserID && col.Role != RoleOwner {
		return NewError(Forbidden, "only the note's author or an owner of the collection can delete it")
	}
	_, err = s.pool.Exec(ctx, `DELETE FROM entry_annotations WHERE id = $1`, id)
	return err
}
