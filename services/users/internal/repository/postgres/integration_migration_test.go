//go:build integration

package postgres

import (
	"context"
	"testing"
)

func TestIntegration_Migration(t *testing.T) {
	ctx := context.Background()
	pool := newTestPoolWithEmptyUsersTable(t)

	usersTableExists := func() bool {
		t.Helper()
		var exists bool
		if err := pool.QueryRow(ctx, `select to_regclass('public.users') is not null`).Scan(&exists); err != nil {
			t.Fatal(err)
		}
		return exists
	}

	// whatever happens below, leave the schema in place for the other tests
	t.Cleanup(func() {
		if !usersTableExists() {
			_ = applyMigrationFile(ctx, pool, upMigrationPath)
		}
	})

	if !usersTableExists() {
		t.Fatal("users table is missing after the up migration")
	}

	// the repository's column list must match the schema
	if _, err := pool.Exec(ctx, `select `+userColumns+` from users u limit 0`); err != nil {
		t.Errorf("repository columns do not match the schema: %v", err)
	}

	if err := applyMigrationFile(ctx, pool, downMigrationPath); err != nil {
		t.Fatalf("down migration: %v", err)
	}
	if usersTableExists() {
		t.Error("users table still exists after the down migration")
	}

	if err := applyMigrationFile(ctx, pool, upMigrationPath); err != nil {
		t.Fatalf("up migration after down: %v", err)
	}
	if !usersTableExists() {
		t.Error("users table is missing after up, down, up")
	}
}
