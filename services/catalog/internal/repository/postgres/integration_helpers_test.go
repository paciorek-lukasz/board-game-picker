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

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
)

const migrationsDirectory = "../../../migrations"

// One PostgreSQL container is shared by all integration tests in this package
// (testcontainers' reaper removes it when the test process exits).
var (
	sharedOnce sync.Once
	sharedPool *pgxpool.Pool
	sharedErr  error
)

// newTestPool returns a pool to a real PostgreSQL with the catalog schema applied
// from the migration file, and with an empty games table.
func newTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	sharedOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		container, err := tcpostgres.Run(ctx, "postgres:16-alpine",
			tcpostgres.WithDatabase("catalog"),
			tcpostgres.WithUsername("catalog"),
			tcpostgres.WithPassword("catalog"),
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

	if _, err := sharedPool.Exec(context.Background(), `truncate games restart identity`); err != nil {
		t.Fatalf("truncate games: %v", err)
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
		migrationSQL, err := os.ReadFile(migrationPath)
		if err != nil {
			return err
		}
		// no arguments: simple protocol, several statements allowed
		if _, err := pool.Exec(ctx, string(migrationSQL)); err != nil {
			return fmt.Errorf("%s: %w", migrationPath, err)
		}
	}
	return nil
}

// gameIDs returns the ids of the games, in order, for comparing against expected ids.
func gameIDs(games []*domain.Game) []int64 {
	ids := make([]int64, 0, len(games))
	for _, g := range games {
		ids = append(ids, g.ID)
	}
	return ids
}

// insertGame stores a game with a fixed id using plain SQL (independent of the code under test).
// Zero numbers become NULL, like in the repository.
func insertGame(t *testing.T, pool *pgxpool.Pool, g domain.Game) {
	t.Helper()

	nonNil := func(s []string) []string {
		if s == nil {
			return []string{}
		}
		return s
	}
	subranks := g.Subranks
	if subranks == nil {
		subranks = []domain.Subrank{}
	}

	_, err := pool.Exec(context.Background(), `
		insert into games (
			id, type, name, description,
			year_published, min_players, max_players, playing_time, min_play_time, max_play_time, min_age,
			mechanics, categories, expansions,
			users_rated, average, bayes_average, std_dev, median, owned, subranks
		) values (
			$1, $2, $3, $4,
			nullif($5::int, 0), nullif($6::int, 0), nullif($7::int, 0), nullif($8::int, 0),
			nullif($9::int, 0), nullif($10::int, 0), nullif($11::int, 0),
			$12::text[], $13::text[], $14::text[],
			$15, $16, $17, $18, $19, $20, $21::jsonb
		)`,
		g.ID, g.Type, g.Name, g.Description,
		g.YearPublished, g.MinPlayers, g.MaxPlayers, g.PlayingTime, g.MinPlayTime, g.MaxPlayTime, g.MinAge,
		nonNil(g.Mechanics), nonNil(g.Categories), nonNil(g.Expansions),
		g.Stats.UsersRated, g.Stats.Average, g.Stats.BayesAverage, g.Stats.StdDev, g.Stats.Median, g.Stats.Owned,
		subranks,
	)
	if err != nil {
		t.Fatalf("insert game %d: %v", g.ID, err)
	}
}

// seedKnownGames inserts six games with known attributes (ids 1-6) used to check filters,
// sorting and paging against expected ids.
func seedKnownGames(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()

	stats := func(rated int64, avg, bayes float64) domain.Stats {
		return domain.Stats{UsersRated: rated, Average: avg, BayesAverage: bayes}
	}

	for _, g := range []domain.Game{
		{ID: 1, Type: "boardgame", Name: "Catan", YearPublished: 1995, MinPlayers: 3, MaxPlayers: 4,
			PlayingTime: 90, MinPlayTime: 60, MaxPlayTime: 120, MinAge: 10,
			Mechanics: []string{"Dice Rolling", "Trading"}, Categories: []string{"Negotiation"},
			Stats: stats(5000, 7.2, 7.0), Subranks: []domain.Subrank{{Name: "strategygames_rank", Value: 5}}},
		{ID: 2, Type: "boardgame", Name: "Pandemic", YearPublished: 2008, MinPlayers: 2, MaxPlayers: 4,
			PlayingTime: 45, MinPlayTime: 45, MaxPlayTime: 45, MinAge: 8,
			Mechanics: []string{"Cooperative Game", "Hand Management"}, Categories: []string{"Medical"},
			Stats: stats(8000, 7.6, 7.5), Subranks: []domain.Subrank{{Name: "strategygames_rank", Value: 2}}},
		{ID: 3, Type: "boardgame", Name: "Wingspan", YearPublished: 2019, MinPlayers: 1, MaxPlayers: 5,
			PlayingTime: 70, MinPlayTime: 40, MaxPlayTime: 70, MinAge: 10,
			Mechanics: []string{"Hand Management", "Dice Rolling"}, Categories: []string{"Animals", "Card Game"},
			Stats: stats(9000, 8.1, 8.0), Subranks: []domain.Subrank{{Name: "strategygames_rank", Value: 1}}},
		{ID: 4, Type: "boardgame", Name: "Dixit", YearPublished: 2008, MinPlayers: 3, MaxPlayers: 8,
			PlayingTime: 30, MinPlayTime: 30, MaxPlayTime: 30, MinAge: 8,
			Mechanics: []string{"Storytelling"}, Categories: []string{"Card Game", "Party Game"},
			Stats: stats(1000, 6.6, 6.5), Subranks: []domain.Subrank{{Name: "familygames_rank", Value: 9}}},
		{ID: 5, Type: "boardgameexpansion", Name: "Catan: Seafarers", YearPublished: 1997, MinPlayers: 3, MaxPlayers: 4,
			PlayingTime: 90, MinPlayTime: 90, MaxPlayTime: 90, MinAge: 10,
			Mechanics: []string{"Dice Rolling", "Trading"}, Categories: []string{"Negotiation"},
			Stats: stats(800, 6.9, 6.8)},
		// nothing is known about this one: numbers are NULL in the database
		{ID: 6, Type: "boardgame", Name: "Mystery Box"},
	} {
		insertGame(t, pool, g)
	}
}
