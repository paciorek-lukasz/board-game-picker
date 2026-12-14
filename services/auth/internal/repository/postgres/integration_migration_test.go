//go:build integration

package postgres

import (
	"context"
	"testing"
)

func TestIntegration_Migration(t *testing.T) {
	ctx := context.Background()
	pool := newEmptyTestPool(t)

	countTables := func() int {
		t.Helper()
		var tableCount int
		err := pool.QueryRow(ctx, `select count(*) from information_schema.tables
			where table_schema = 'public' and table_name in ('credentials', 'sessions', 'refresh_tokens')`).Scan(&tableCount)
		if err != nil {
			t.Fatal(err)
		}
		return tableCount
	}
	// whatever happens below, leave the schema in place for the other tests
	t.Cleanup(func() {
		if countTables() != 3 {
			_ = applyMigrationFiles(ctx, pool, "*.down.sql", true)
			_ = applyMigrationFiles(ctx, pool, "*.up.sql", false)
		}
	})

	if got := countTables(); got != 3 {
		t.Fatalf("after up: %d tables, want 3", got)
	}
	if err := applyMigrationFiles(ctx, pool, "*.down.sql", true); err != nil {
		t.Fatalf("down migrations: %v", err)
	}
	if got := countTables(); got != 0 {
		t.Errorf("after down: %d tables, want 0", got)
	}
	if err := applyMigrationFiles(ctx, pool, "*.up.sql", false); err != nil {
		t.Fatalf("up migrations after down: %v", err)
	}
	if got := countTables(); got != 3 {
		t.Errorf("after up again: %d tables, want 3", got)
	}
}
