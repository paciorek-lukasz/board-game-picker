//go:build integration

package postgres

import (
	"context"
	"testing"
)

func TestIntegration_Migration(t *testing.T) {
	ctx := context.Background()
	pool := newTestPoolWithEmptyUsersTable(t)

	tableExists := func(tableName string) bool {
		t.Helper()
		var exists bool
		if err := pool.QueryRow(ctx, `select to_regclass('public.' || $1) is not null`, tableName).Scan(&exists); err != nil {
			t.Fatal(err)
		}
		return exists
	}
	allTablesExist := func() bool { return tableExists("users") && tableExists("shelf_items") }
	noTableExists := func() bool { return !tableExists("users") && !tableExists("shelf_items") }

	// whatever happens below, leave the schema in place for the other tests
	t.Cleanup(func() {
		if !allTablesExist() {
			_ = applyAllDownMigrations(ctx, pool)
			_ = applyAllUpMigrations(ctx, pool)
		}
	})

	if !allTablesExist() {
		t.Fatal("users or shelf_items table is missing after the up migrations")
	}

	// the repository's column lists must match the schema
	if _, err := pool.Exec(ctx, `select `+userColumns+` from users u limit 0`); err != nil {
		t.Errorf("user columns do not match the schema: %v", err)
	}

	if err := applyAllDownMigrations(ctx, pool); err != nil {
		t.Fatalf("down migrations: %v", err)
	}
	if !noTableExists() {
		t.Error("a table still exists after the down migrations")
	}

	if err := applyAllUpMigrations(ctx, pool); err != nil {
		t.Fatalf("up migrations after down: %v", err)
	}
	if !allTablesExist() {
		t.Error("a table is missing after up, down, up")
	}
}
