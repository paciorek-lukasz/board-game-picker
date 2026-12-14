//go:build integration

package postgres

import (
	"context"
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
)

const migrationsDirectory = "../../../migrations"

// One PostgreSQL container is shared by all integration tests in this package
// (testcontainers' reaper removes it when the test process exits).
var (
	sharedOnce sync.Once
	sharedPool *pgxpool.Pool
	sharedErr  error
)

// newEmptyTestRepository returns a repository on a real PostgreSQL with the schema applied
// from the migration files, and with empty tables.
func newEmptyTestRepository(t *testing.T) *postgresRepository {
	t.Helper()
	return NewPostgresRepository(newEmptyTestPool(t))
}

func newEmptyTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	sharedOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		container, err := tcpostgres.Run(ctx, "postgres:16-alpine",
			tcpostgres.WithDatabase("auth"),
			tcpostgres.WithUsername("auth"),
			tcpostgres.WithPassword("auth"),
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

		sharedPool, sharedErr = pgxpool.New(ctx, dsn)
		if sharedErr == nil {
			sharedErr = applyMigrationFiles(ctx, sharedPool, "*.up.sql", false)
		}
	})
	if sharedErr != nil {
		t.Fatalf("start test database: %v", sharedErr)
	}

	if _, err := sharedPool.Exec(context.Background(), `truncate credentials restart identity cascade`); err != nil {
		t.Fatalf("truncate tables: %v", err)
	}
	return sharedPool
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
		migrationSQL, err := os.ReadFile(migrationPath)
		if err != nil {
			return err
		}
		// no arguments: simple protocol, several statements allowed
		if _, err := pool.Exec(ctx, string(migrationSQL)); err != nil {
			return err
		}
	}
	return nil
}
