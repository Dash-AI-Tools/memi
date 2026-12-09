package core

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ObjectStore keeps attachment bytes outside PostgreSQL (a SeaweedFS S3
// bucket in production). Core decides what goes there and who may read it;
// the store only moves bytes.
type ObjectStore interface {
	// Put writes data under key.
	Put(ctx context.Context, key, contentType string, data []byte) error
	// Get opens the object under key; a missing object wraps fs.ErrNotExist.
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	// Delete removes the object under key; a missing object is not an error.
	Delete(ctx context.Context, key string) error
}

// errStorageUnavailable is returned when the object store cannot be used.
func errStorageUnavailable() error {
	return NewError(Unavailable, "file storage is temporarily unavailable; try again in a few minutes")
}

// storesInObjects reports whether a new attachment of this normalized content
// type goes to the object store: raster images only, never SVG (which can
// carry scripts and stays with the other non-image files).
func (s *Service) storesInObjects(contentType string) bool {
	return s.cfg.Objects != nil && strings.HasPrefix(contentType, "image/") && contentType != "image/svg+xml"
}

// objectKey names an attachment's object; it embeds both ids so a leftover
// object can be traced to its collection and (missing) attachment row.
func objectKey(collectionID, attachmentID string) string {
	return "attachments/" + collectionID + "/" + attachmentID
}

// newUUID returns a random (version 4) UUID.
func newUUID() string {
	b := randomBytes(16)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// queueObjectDeletion schedules an object for removal by the purge worker.
// Deleting an attachment row queues its key through a database trigger; this
// covers objects whose row was never committed.
func (s *Service) queueObjectDeletion(ctx context.Context, key string) {
	if _, err := s.pool.Exec(ctx, `INSERT INTO attachment_object_deletions (storage_key) VALUES ($1)
		ON CONFLICT (storage_key) DO NOTHING`, key); err != nil {
		slog.Error("queue object deletion", "key", key, "err", err)
	}
	s.nudgePurge()
}

// nudgePurge wakes the purge worker without blocking.
func (s *Service) nudgePurge() {
	select {
	case s.purgeNow <- struct{}{}:
	default:
	}
}

// PurgeDeletedObjects removes up to limit queued objects from the store and
// returns how many it removed. Rows are claimed with SKIP LOCKED so several
// Memi replicas can run it at once. It stops at the first failure (usually
// an outage) and records the error for that key; the next run retries.
func (s *Service) PurgeDeletedObjects(ctx context.Context, limit int) (int, error) {
	if s.cfg.Objects == nil {
		return 0, nil
	}
	done := 0
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT storage_key FROM attachment_object_deletions
			ORDER BY attempts, enqueued_at, storage_key LIMIT $1 FOR UPDATE SKIP LOCKED`, limit)
		if err != nil {
			return err
		}
		keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, key := range keys {
			if derr := s.cfg.Objects.Delete(ctx, key); derr != nil {
				_, err := tx.Exec(ctx, `UPDATE attachment_object_deletions SET attempts = attempts + 1, last_error = $2
					WHERE storage_key = $1`, key, derr.Error())
				if err != nil {
					return err
				}
				return nil // commit the recorded failure; retry later
			}
			if _, err := tx.Exec(ctx, `DELETE FROM attachment_object_deletions WHERE storage_key = $1`, key); err != nil {
				return err
			}
			done++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return done, nil
}

// purgeBatch is how many queued objects one PurgeDeletedObjects call handles.
const purgeBatch = 50

// RunObjectPurger empties the deletion queue every interval and whenever an
// attachment is deleted, until ctx ends. It does nothing without a store.
func (s *Service) RunObjectPurger(ctx context.Context, every time.Duration) {
	if s.cfg.Objects == nil {
		return
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		for {
			n, err := s.PurgeDeletedObjects(ctx, purgeBatch)
			if err != nil && ctx.Err() == nil {
				slog.Error("purge deleted attachment objects", "err", err)
			}
			if err != nil || n < purgeBatch {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-s.purgeNow:
		}
	}
}

// CountObjectAttachments returns how many attachments keep their bytes in the
// object store (used to warn when storage is disabled while some still do).
func (s *Service) CountObjectAttachments(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM attachments WHERE storage_key IS NOT NULL`).Scan(&n)
	return n, err
}
