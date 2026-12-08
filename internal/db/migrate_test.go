package db_test

import (
	"context"
	"path/filepath"
	"sync"
	"testing"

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
	for _, table := range []string{"users", "sessions", "api_tokens", "collections", "collection_members", "invites", "entry_types", "entries", "attachments", "dashboards", "entry_annotations", "entry_assignees"} {
		var reg *string
		if err := pool.QueryRow(ctx, `SELECT to_regclass($1)::text`, table).Scan(&reg); err != nil || reg == nil {
			t.Errorf("table %s missing (%v)", table, err)
		}
	}
}
