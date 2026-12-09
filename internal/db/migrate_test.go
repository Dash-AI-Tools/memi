package db_test

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Dash-AI-Tools/memi/internal/core"
	"github.com/Dash-AI-Tools/memi/internal/db"
	"github.com/Dash-AI-Tools/memi/internal/testdb"
)

func TestMigrateIdempotentAndConcurrent(t *testing.T) {
	pool, _ := testdb.New(t) // already migrated once
	ctx := context.Background()
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for range 6 {
		wg.Add(1)
		go func() { defer wg.Done(); errs <- db.Migrate(ctx, pool) }()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent migrate: %v", err)
		}
	}
	var n int
	files, _ := filepath.Glob("migrations/*.sql")
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM schema_migrations`).Scan(&n); err != nil || n != len(files) || n < 2 {
		t.Fatalf("schema_migrations rows = %d (want one per file, %d), err %v", n, len(files), err)
	}
	for _, table := range []string{"users", "sessions", "api_tokens", "collections", "collection_members", "invites", "entry_types", "entries", "attachments", "dashboards", "entry_annotations", "entry_assignees", "attachment_object_deletions"} {
		var reg *string
		if err := pool.QueryRow(ctx, `SELECT to_regclass($1)::text`, table).Scan(&reg); err != nil || reg == nil {
			t.Errorf("table %s missing (%v)", table, err)
		}
	}
}

// TestAttachmentObjectStorageMigration upgrades a database holding a
// PostgreSQL attachment and checks that deletes queue object keys.
func TestAttachmentObjectStorageMigration(t *testing.T) {
	pool, _ := testdb.New(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	// Roll the schema back to 0002, as on an existing installation.
	exec(`DROP TRIGGER attachments_queue_object_deletion ON attachments`)
	exec(`DROP FUNCTION queue_attachment_object_deletion()`)
	exec(`DROP TABLE attachment_object_deletions`)
	exec(`ALTER TABLE attachments DROP CONSTRAINT attachments_one_store, DROP COLUMN storage_key, ALTER COLUMN content SET NOT NULL`)
	exec(`DELETE FROM schema_migrations WHERE version = '0003_attachment_object_storage'`)

	svc := core.NewService(pool, core.Config{BcryptCost: 4, AllowSignup: true})
	u, err := svc.Register(ctx, core.RegisterInput{Name: "Ana", Email: "ana@example.com", Password: "correct horse battery"})
	if err != nil {
		t.Fatal(err)
	}
	ana := core.Actor{UserID: u.ID, Scope: core.ScopeWrite}
	col, err := svc.CreateCollection(ctx, ana, core.CreateCollectionInput{Name: "Casa"})
	if err != nil {
		t.Fatal(err)
	}
	newEntry := func() string {
		e, err := svc.CreateEntry(ctx, ana, col.ID, core.CreateEntryInput{Type: "note", Title: "x"})
		if err != nil {
			t.Fatal(err)
		}
		return e.ID
	}
	legacyEntry := newEntry()
	var legacyID string
	if err := pool.QueryRow(ctx, `INSERT INTO attachments (entry_id, collection_id, filename, content_type, size_bytes, content)
		VALUES ($1, $2, 'receipt.pdf', 'application/pdf', 8, '%PDF-1.4') RETURNING id`, legacyEntry, col.ID).Scan(&legacyID); err != nil {
		t.Fatal(err)
	}

	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate to 0003: %v", err)
	}
	_, rc, err := svc.GetAttachmentContent(ctx, ana, legacyID)
	if err != nil {
		t.Fatalf("legacy attachment unreadable: %v", err)
	}
	_ = rc.Close()

	addObject := func(entryID, key string) {
		t.Helper()
		exec(`INSERT INTO attachments (entry_id, collection_id, filename, content_type, size_bytes, storage_key)
			VALUES ($1, $2, 'p.png', 'image/png', 1, $3)`, entryID, col.ID, key)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO attachments (entry_id, collection_id, filename, content_type, size_bytes)
		VALUES ($1, $2, 'p.png', 'image/png', 1)`, legacyEntry, col.ID); err == nil {
		t.Error("row without content or storage_key accepted")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO attachments (entry_id, collection_id, filename, content_type, size_bytes, content, storage_key)
		VALUES ($1, $2, 'p.png', 'image/png', 1, 'x', 'both')`, legacyEntry, col.ID); err == nil {
		t.Error("row with both content and storage_key accepted")
	}

	e1, e2 := newEntry(), newEntry()
	addObject(e1, "k/direct")
	addObject(e1, "k/entry")
	addObject(e2, "k/collection")
	exec(`DELETE FROM attachments WHERE storage_key = 'k/direct'`)
	exec(`DELETE FROM entries WHERE id = $1`, e1)
	exec(`DELETE FROM attachments WHERE id = $1`, legacyID) // PostgreSQL row: nothing to queue
	exec(`DELETE FROM collections WHERE id = $1`, col.ID)

	rows, err := pool.Query(ctx, `SELECT storage_key FROM attachment_object_deletions ORDER BY storage_key`)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(keys, ",") != "k/collection,k/direct,k/entry" {
		t.Fatalf("queued keys = %v", keys)
	}
}
