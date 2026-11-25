//go:build integration

package postgres

import (
	"context"
	"testing"
)

func TestIntegration_Migration(t *testing.T) {
	ctx := context.Background()
	pool := newTestPool(t)

	tableExists := func() bool {
		t.Helper()
		var exists bool
		if err := pool.QueryRow(ctx, `select to_regclass('public.games') is not null`).Scan(&exists); err != nil {
			t.Fatal(err)
		}
		return exists
	}

	// whatever happens below, leave the schema in place for the other tests
	t.Cleanup(func() {
		if !tableExists() {
			_ = applyMigration(ctx, pool, upMigrationPath)
		}
	})

	if !tableExists() {
		t.Fatal("games table is missing after the up migration")
	}

	// the repository's column list must match the schema
	if _, err := pool.Exec(ctx, `select `+getGameColumns+` from games g limit 0`); err != nil {
		t.Errorf("repository columns do not match the schema: %v", err)
	}

	if err := applyMigration(ctx, pool, downMigrationPath); err != nil {
		t.Fatalf("down migration: %v", err)
	}
	if tableExists() {
		t.Error("games table still exists after the down migration")
	}

	if err := applyMigration(ctx, pool, upMigrationPath); err != nil {
		t.Fatalf("up migration after down: %v", err)
	}
	if !tableExists() {
		t.Error("games table is missing after up, down, up")
	}
}
