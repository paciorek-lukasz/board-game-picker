//go:build integration

package postgres

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
)

const migrationsDirectory = "../../../migrations"

// One PostgreSQL container is shared by all integration tests in this package
// (testcontainers' reaper removes it when the test process exits).
var (
	sharedOnce sync.Once
	sharedPool *pgxpool.Pool
	sharedErr  error
)

// newTestPoolWithEmptyUsersTable returns a pool to a real PostgreSQL with the users schema applied
// from the migration file, and with an empty users table.
func newTestPoolWithEmptyUsersTable(t *testing.T) *pgxpool.Pool {
	t.Helper()

	sharedOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		container, err := tcpostgres.Run(ctx, "postgres:16-alpine",
			tcpostgres.WithDatabase("users"),
			tcpostgres.WithUsername("users"),
			tcpostgres.WithPassword("users"),
			testcontainers.WithWaitStrategy(
				wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(time.Minute),
			),
		)
		if err != nil {
			sharedErr = err
			return
		}

		dsn, err := container.ConnectionString(ctx, "sslmode=disable")
		if err != nil {
			sharedErr = err
			return
		}

		pool, err := pgxpool.New(ctx, dsn)
		if err != nil {
			sharedErr = err
			return
		}

		sharedPool = pool
		sharedErr = applyAllUpMigrations(ctx, pool)
	})
	if sharedErr != nil {
		t.Fatalf("start test database: %v", sharedErr)
	}

	if _, err := sharedPool.Exec(context.Background(), `truncate users restart identity cascade`); err != nil {
		t.Fatalf("truncate users: %v", err)
	}

	return sharedPool
}

// applyAllUpMigrations applies every *.up.sql file in order (000001, 000002, ...).
func applyAllUpMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	return applyMigrationFiles(ctx, pool, "*.up.sql", false)
}

// applyAllDownMigrations reverts every migration, the newest first.
func applyAllDownMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	return applyMigrationFiles(ctx, pool, "*.down.sql", true)
}

func applyMigrationFiles(ctx context.Context, pool *pgxpool.Pool, filePattern string, newestFirst bool) error {
	migrationPaths, err := filepath.Glob(filepath.Join(migrationsDirectory, filePattern))
	if err != nil {
		return err
	}
	sort.Strings(migrationPaths)
	if newestFirst {
		slices.Reverse(migrationPaths)
	}

	for _, migrationPath := range migrationPaths {
		if err := applyMigrationFile(ctx, pool, migrationPath); err != nil {
			return fmt.Errorf("%s: %w", migrationPath, err)
		}
	}
	return nil
}

func applyMigrationFile(ctx context.Context, pool *pgxpool.Pool, path string) error {
	migrationSQL, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	_, err = pool.Exec(ctx, string(migrationSQL)) // no arguments: simple protocol, several statements allowed
	return err
}

func stringPtr(value string) *string { return &value }

func boolPtr(value bool) *bool { return &value }

func int32Ptr(value int32) *int32 { return &value }

// extractUserIDs returns the ids of the users, in order, for comparing against expected ids.
func extractUserIDs(users []*domain.User) []int64 {
	userIDs := make([]int64, 0, len(users))
	for _, user := range users {
		userIDs = append(userIDs, user.ID)
	}
	return userIDs
}

// insertUserWithFixedID stores a user with a fixed id, join time and state using plain SQL
// (independent of the code under test).
func insertUserWithFixedID(t *testing.T, pool *pgxpool.Pool, user domain.User) {
	t.Helper()

	_, err := pool.Exec(context.Background(), `
		insert into users (id, username, display_name, bio, country, joined_at, is_active)
		overriding system value
		values ($1, $2, $3, $4, $5, $6, $7)`,
		user.ID, user.Username, user.DisplayName, user.Bio, user.Country, user.JoinedAt, user.IsActive,
	)
	if err != nil {
		t.Fatalf("insert user %d: %v", user.ID, err)
	}
}

// insertSixKnownUsers inserts six users with known attributes (ids 1-6) used to check filters,
// sorting and paging against expected ids.
//
//	id  username  country  joined      active
//	1   Anna      Poland   2022-03-01  yes
//	2   bob       Italy    2021-05-01  yes
//	3   Carla     Poland   2023-07-01  no
//	4   dave      Germany  2020-01-01  yes
//	5   Annabel   Italy    2024-02-01  no
//	6   Zed       (none)   2025-01-01  yes
func insertSixKnownUsers(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()

	parseDate := func(dateText string) time.Time {
		parsedDate, err := time.Parse("2006-01-02", dateText)
		if err != nil {
			t.Fatal(err)
		}
		return parsedDate
	}

	for _, user := range []domain.User{
		{ID: 1, Username: "Anna", Country: "Poland", JoinedAt: parseDate("2022-03-01"), IsActive: true},
		{ID: 2, Username: "bob", Country: "Italy", JoinedAt: parseDate("2021-05-01"), IsActive: true},
		{ID: 3, Username: "Carla", Country: "Poland", JoinedAt: parseDate("2023-07-01")},
		{ID: 4, Username: "dave", Country: "Germany", JoinedAt: parseDate("2020-01-01"), IsActive: true},
		{ID: 5, Username: "Annabel", Country: "Italy", JoinedAt: parseDate("2024-02-01")},
		{ID: 6, Username: "Zed", JoinedAt: parseDate("2025-01-01"), IsActive: true},
	} {
		insertUserWithFixedID(t, pool, user)
	}
}

func equalInt32Pointers(first, second *int32) bool {
	if first == nil || second == nil {
		return first == second
	}
	return *first == *second
}

func equalStringPointers(first, second *string) bool {
	if first == nil || second == nil {
		return first == second
	}
	return *first == *second
}

func describeInt32Pointer(value *int32) string {
	if value == nil {
		return "<nil>"
	}
	return fmt.Sprintf("%d", *value)
}

func describeStringPointer(value *string) string {
	if value == nil {
		return "<nil>"
	}
	return fmt.Sprintf("%q", *value)
}

// setShelfItemAddedAt overwrites added_at with plain SQL, so that tests can tell an unchanged
// timestamp from a fresh one without sleeping.
func setShelfItemAddedAt(t *testing.T, pool *pgxpool.Pool, userID int64, gameID int64, addedAt time.Time) {
	t.Helper()

	if _, err := pool.Exec(context.Background(),
		`update shelf_items set added_at = $3 where user_id = $1 and game_id = $2`, userID, gameID, addedAt); err != nil {
		t.Fatalf("set added_at of game %d: %v", gameID, err)
	}
}

// extractGameIDs returns the game ids of the shelf items, in order, for comparing against expected ids.
func extractGameIDs(items []*domain.ShelfItem) []int64 {
	gameIDs := make([]int64, 0, len(items))
	for _, item := range items {
		gameIDs = append(gameIDs, item.GameID)
	}
	return gameIDs
}

// insertShelfItemWithFixedAddedAt stores a shelf item with plain SQL (independent of the code
// under test), so that tests control the order of the shelf.
func insertShelfItemWithFixedAddedAt(t *testing.T, pool *pgxpool.Pool, userID int64, gameID int64, section domain.ShelfSection, addedAt time.Time) {
	t.Helper()

	if _, err := pool.Exec(context.Background(),
		`insert into shelf_items (user_id, game_id, section, added_at) values ($1, $2, $3, $4)`,
		userID, gameID, string(section), addedAt); err != nil {
		t.Fatalf("insert shelf item %d: %v", gameID, err)
	}
}

// insertFiveKnownShelfItems fills the shelf of a user with known items. Whole shelf, newest
// first (ties by game id): 11, 12, 14, 10, 13.
//
//	game  section   added_at
//	10    owned     2024-01-03
//	11    wishlist  2024-01-05
//	12    owned     2024-01-05
//	13    wishlist  2024-01-01
//	14    owned     2024-01-04
func insertFiveKnownShelfItems(t *testing.T, pool *pgxpool.Pool, userID int64) {
	t.Helper()

	day := func(dayOfJanuary int) time.Time { return time.Date(2024, 1, dayOfJanuary, 12, 0, 0, 0, time.UTC) }

	insertShelfItemWithFixedAddedAt(t, pool, userID, 10, domain.ShelfSectionOwned, day(3))
	insertShelfItemWithFixedAddedAt(t, pool, userID, 11, domain.ShelfSectionWishlist, day(5))
	insertShelfItemWithFixedAddedAt(t, pool, userID, 12, domain.ShelfSectionOwned, day(5))
	insertShelfItemWithFixedAddedAt(t, pool, userID, 13, domain.ShelfSectionWishlist, day(1))
	insertShelfItemWithFixedAddedAt(t, pool, userID, 14, domain.ShelfSectionOwned, day(4))
}

// clockSkewTolerance allows for the clock of the database container running slightly ahead of
// the clock of the machine that runs the tests.
const clockSkewTolerance = 5 * time.Second
