//go:build integration

package postgres

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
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

// The default shelf page (both sections, newest first) must not have to sort the whole shelf of
// a user: an index has to serve its order. A tiny table makes the planner prefer a sequential
// scan whatever the indexes, so the test forbids sequential scans and asks which index the
// plan uses.
func TestIntegration_TheUnfilteredShelfPageIsServedByAnIndexInItsOrder(t *testing.T) {
	ctx := context.Background()
	pool := newTestPoolWithEmptyUsersTable(t)

	transaction, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = transaction.Rollback(ctx) }()

	if _, err := transaction.Exec(ctx, `set local enable_seqscan = off; set local enable_sort = off`); err != nil {
		t.Fatalf("set planner options: %v", err)
	}
	rows, err := transaction.Query(ctx, `explain select `+shelfColumns+` from shelf_items s
		where s.user_id = 1 order by s.added_at desc, s.game_id limit 50`)
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	planLines, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("read the plan: %v", err)
	}

	plan := strings.Join(planLines, "\n")
	if !strings.Contains(plan, "shelf_items_by_user") {
		t.Errorf("plan:\n%s\nwant it to use the index shelf_items_by_user for the order, without a sort", plan)
	}
}
