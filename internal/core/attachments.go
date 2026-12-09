package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const (
	maxAttachmentsPerEntry = 20
	maxFilenameRunes       = 120
)

// Attachment is file metadata; the content is only read by GetAttachmentContent,
// from PostgreSQL or the object store.
type Attachment struct {
	ID             string    `json:"id"`
	EntryID        string    `json:"entry_id"`
	Filename       string    `json:"filename"`
	ContentType    string    `json:"content_type"`
	SizeBytes      int64     `json:"size_bytes"`
	UploadedBy     string    `json:"uploaded_by,omitempty"`
	UploadedByName string    `json:"uploaded_by_name,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	URL            string    `json:"url"`
}

// AttachmentURL returns the stable download URL of an attachment.
func (s *Service) AttachmentURL(id string) string {
	return strings.TrimRight(s.cfg.BaseURL, "/") + "/files/" + id
}

const attachmentCols = `a.id, a.entry_id, a.collection_id, a.filename, a.content_type, a.size_bytes,
	coalesce(a.created_by::text, ''), coalesce(u.name, ''), a.created_at`

func (s *Service) scanAttachment(row pgx.Row) (*Attachment, string, error) {
	a := &Attachment{}
	var cid string
	if err := row.Scan(&a.ID, &a.EntryID, &cid, &a.Filename, &a.ContentType, &a.SizeBytes, &a.UploadedBy, &a.UploadedByName, &a.CreatedAt); err != nil {
		return nil, "", err
	}
	a.URL = s.AttachmentURL(a.ID)
	return a, cid, nil
}

// sanitizeFilename keeps a safe base name: no path components, control or
// shell/HTTP-header-hostile characters, bounded length (extension preserved).
func sanitizeFilename(name string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	var b strings.Builder
	for _, r := range name {
		switch {
		case unicode.IsControl(r), !unicode.IsPrint(r):
		case strings.ContainsRune(`"<>:*?|;`, r):
			b.WriteByte('_')
		default:
			b.WriteRune(r)
		}
	}
	name = strings.Trim(strings.TrimSpace(b.String()), ".")
	if utf8.RuneCountInString(name) > maxFilenameRunes {
		ext := ""
		if i := strings.LastIndex(name, "."); i > 0 && utf8.RuneCountInString(name[i:]) <= 16 {
			ext = name[i:]
		}
		r := []rune(name)
		name = string(r[:maxFilenameRunes-utf8.RuneCountInString(ext)]) + ext
	}
	if name == "" {
		return "file"
	}
	return name
}

func normalizeContentType(ct string, data []byte) string {
	if mt, _, err := mime.ParseMediaType(strings.TrimSpace(ct)); err == nil && strings.Contains(mt, "/") && mt != "application/octet-stream" {
		return strings.ToLower(mt)
	}
	sniffed := http.DetectContentType(data)
	if mt, _, err := mime.ParseMediaType(sniffed); err == nil {
		return strings.ToLower(mt)
	}
	return "application/octet-stream"
}

// AddAttachment stores a file on an entry (editor role). Files over
// Config.MaxUploadBytes are TooLarge; an entry holds at most 20 attachments.
// An empty contentType is detected from the content. With an ObjectStore
// configured, raster images are written there before the row is committed;
// if the store fails the upload is Unavailable and nothing is created.
func (s *Service) AddAttachment(ctx context.Context, actor Actor, entryID, filename, contentType string, data []byte) (*Attachment, error) {
	col, err := s.authorizeEntry(ctx, actor, entryID, RoleEditor)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, NewValidation("the file is empty", map[string]string{"content": "is empty"})
	}
	if max := s.cfg.MaxUploadBytes; max > 0 && int64(len(data)) > max {
		return nil, NewError(TooLarge, "file is %d bytes; the maximum attachment size is %d bytes (%.1f MB)", len(data), max, float64(max)/(1<<20))
	}
	filename = sanitizeFilename(filename)
	contentType = normalizeContentType(contentType, data)
	checkLimit := func(q querier) error {
		var n int
		if err := q.QueryRow(ctx, `SELECT count(*) FROM attachments WHERE entry_id = $1`, entryID).Scan(&n); err != nil {
			return err
		}
		if n >= maxAttachmentsPerEntry {
			return NewValidation(fmt.Sprintf("an entry can have at most %d attachments", maxAttachmentsPerEntry),
				map[string]string{"attachments": "limit reached; delete one first"})
		}
		return nil
	}

	id := newUUID()
	var key string
	content := data
	if s.storesInObjects(contentType) {
		// Check the limit before writing an object; the transaction below
		// checks again under the entry lock.
		if err := checkLimit(s.pool); err != nil {
			return nil, err
		}
		key, content = objectKey(col.ID, id), nil
		if err := s.cfg.Objects.Put(ctx, key, contentType, data); err != nil {
			slog.Error("store attachment object", "key", key, "err", err)
			return nil, errStorageUnavailable()
		}
	}
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM entries WHERE id = $1 FOR UPDATE`, entryID); err != nil {
			return err
		}
		if err := checkLimit(tx); err != nil {
			return err
		}
		var storageKey *string
		if key != "" {
			storageKey = &key
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO attachments (id, entry_id, collection_id, filename, content_type, size_bytes, content, storage_key, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			id, entryID, col.ID, filename, contentType, len(data), content, storageKey, actor.UserID)
		return err
	})
	if err != nil {
		if key != "" {
			s.queueObjectDeletion(context.WithoutCancel(ctx), key)
		}
		return nil, err
	}
	a, _, err := s.scanAttachment(s.pool.QueryRow(ctx, `SELECT `+attachmentCols+`
		FROM attachments a LEFT JOIN users u ON u.id = a.created_by WHERE a.id = $1`, id))
	return a, err
}

// ListAttachments returns an entry's attachment metadata (never content).
func (s *Service) ListAttachments(ctx context.Context, actor Actor, entryID string) ([]Attachment, error) {
	if _, err := s.authorizeEntry(ctx, actor, entryID, RoleViewer); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT `+attachmentCols+`
		FROM attachments a LEFT JOIN users u ON u.id = a.created_by WHERE a.entry_id = $1 ORDER BY a.created_at, a.id`, entryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Attachment{}
	for rows.Next() {
		a, _, err := s.scanAttachment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

// attachmentCollection authorizes access through the attachment's collection.
func (s *Service) attachmentCollection(ctx context.Context, actor Actor, id string, min Role) error {
	if min.rank() > RoleViewer.rank() {
		if err := actor.requireWrite(); err != nil {
			return err
		}
	}
	notFound := NewError(NotFound, "attachment not found")
	if !ValidUUID(id) {
		return notFound
	}
	var cid string
	if err := s.pool.QueryRow(ctx, `SELECT collection_id FROM attachments WHERE id = $1`, id).Scan(&cid); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound
		}
		return err
	}
	if _, err := s.Authorize(ctx, actor, cid, min); err != nil {
		if IsKind(err, NotFound) {
			return notFound
		}
		return err
	}
	return nil
}

// GetAttachmentContent returns the attachment metadata and a reader over its
// bytes (any member of the entry's collection); the caller closes it.
// Non-members get NotFound before any content is read. Bytes in the object
// store are Unavailable while the store is down or not configured.
func (s *Service) GetAttachmentContent(ctx context.Context, actor Actor, id string) (*Attachment, io.ReadCloser, error) {
	if err := s.attachmentCollection(ctx, actor, id, RoleViewer); err != nil {
		return nil, nil, err
	}
	var content []byte
	var key string
	row := s.pool.QueryRow(ctx, `SELECT `+attachmentCols+`, a.content, coalesce(a.storage_key, '')
		FROM attachments a LEFT JOIN users u ON u.id = a.created_by WHERE a.id = $1`, id)
	a := &Attachment{}
	var cid string
	if err := row.Scan(&a.ID, &a.EntryID, &cid, &a.Filename, &a.ContentType, &a.SizeBytes, &a.UploadedBy, &a.UploadedByName, &a.CreatedAt, &content, &key); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, NewError(NotFound, "attachment not found")
		}
		return nil, nil, err
	}
	a.URL = s.AttachmentURL(a.ID)
	if key == "" {
		return a, io.NopCloser(bytes.NewReader(content)), nil
	}
	if s.cfg.Objects == nil {
		slog.Error("attachment is in object storage but MEMI_S3_* is not configured", "attachment", a.ID)
		return nil, nil, errStorageUnavailable()
	}
	body, err := s.cfg.Objects.Get(ctx, key)
	if errors.Is(err, fs.ErrNotExist) {
		slog.Error("attachment object is missing", "attachment", a.ID, "key", key)
		return nil, nil, NewError(NotFound, "attachment content not found; it may have been lost from file storage")
	}
	if err != nil {
		slog.Error("read attachment object", "attachment", a.ID, "key", key, "err", err)
		return nil, nil, errStorageUnavailable()
	}
	return a, body, nil
}

// DeleteAttachment removes an attachment (editor role). An object-store copy
// is queued for deletion by the database and removed in the background.
func (s *Service) DeleteAttachment(ctx context.Context, actor Actor, id string) error {
	if err := s.attachmentCollection(ctx, actor, id, RoleEditor); err != nil {
		return err
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM attachments WHERE id = $1`, id); err != nil {
		return err
	}
	s.nudgePurge()
	return nil
}
