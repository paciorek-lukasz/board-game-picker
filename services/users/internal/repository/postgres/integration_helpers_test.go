//go:build integration

package postgres

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
)

const (
	upMigrationPath   = "../../../migrations/000001_create_users.up.sql"
	downMigrationPath = "../../../migrations/000001_create_users.down.sql"
)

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
		sharedErr = applyMigrationFile(ctx, pool, upMigrationPath)
	})
	if sharedErr != nil {
		t.Fatalf("start test database: %v", sharedErr)
	}

	if _, err := sharedPool.Exec(context.Background(), `truncate users restart identity`); err != nil {
		t.Fatalf("truncate users: %v", err)
	}

	return sharedPool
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
