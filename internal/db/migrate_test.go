package db_test

import (
	"context"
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
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM schema_migrations`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("schema_migrations rows = %d, err %v", n, err)
	}
	for _, table := range []string{"users", "sessions", "api_tokens", "collections", "collection_members", "invites", "entry_types", "entries", "attachments", "dashboards"} {
		var reg *string
		if err := pool.QueryRow(ctx, `SELECT to_regclass($1)::text`, table).Scan(&reg); err != nil || reg == nil {
			t.Errorf("table %s missing (%v)", table, err)
		}
	}
}
