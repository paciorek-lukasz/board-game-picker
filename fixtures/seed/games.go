package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const batchSize = 500

const upsertGameQuery = `
	insert into games (
		id, type, name, description,
		year_published, min_players, max_players, playing_time, min_play_time, max_play_time, min_age,
		mechanics, categories, expansions,
		users_rated, average, bayes_average, std_dev, median, owned,
		subranks
	) values (
		$1, $2, $3, $4,
		$5, $6, $7, $8, $9, $10, $11,
		$12, $13, $14,
		$15, $16, $17, $18, $19, $20,
		$21::jsonb
	)
	on conflict (id) do update set
		type = excluded.type,
		name = excluded.name,
		description = excluded.description,
		year_published = excluded.year_published,
		min_players = excluded.min_players,
		max_players = excluded.max_players,
		playing_time = excluded.playing_time,
		min_play_time = excluded.min_play_time,
		max_play_time = excluded.max_play_time,
		min_age = excluded.min_age,
		mechanics = excluded.mechanics,
		categories = excluded.categories,
		expansions = excluded.expansions,
		users_rated = excluded.users_rated,
		average = excluded.average,
		bayes_average = excluded.bayes_average,
		std_dev = excluded.std_dev,
		median = excluded.median,
		owned = excluded.owned,
		subranks = excluded.subranks`

// Ids come from the fixture, so the identity sequence has to catch up,
// otherwise the first AddGame would try to reuse id 1.
const syncSequenceQuery = `select setval(pg_get_serial_sequence('games', 'id'), (select max(id) from games))`

// runGames loads the games fixture into the catalog database.
func runGames(arguments []string) error {
	flags := flag.NewFlagSet("games", flag.ExitOnError)
	file := flags.String("file", "../games_fixture.json", "path to the games fixture")
	_ = flags.Parse(arguments)

	dbURL, err := databaseURL("CATALOG")
	if err != nil {
		return err
	}

	f, err := os.Open(*file)
	if err != nil {
		return fmt.Errorf("open fixture: %w", err)
	}
	defer f.Close()

	games, err := parseGames(f)
	if err != nil {
		return fmt.Errorf("parse %s: %w", *file, err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	conn, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer conn.Close(context.Background())

	start := time.Now()
	if err := load(ctx, conn, games); err != nil {
		return err
	}

	var total int
	if err := conn.QueryRow(ctx, `select count(*) from games`).Scan(&total); err != nil {
		return fmt.Errorf("count games: %w", err)
	}

	fmt.Printf("seeded %d games from %s in %s (table now has %d games)\n",
		len(games), *file, time.Since(start).Round(time.Millisecond), total)

	return nil
}

// load upserts all games in one transaction (all or nothing) and syncs the id sequence.
func load(ctx context.Context, conn *pgx.Conn, games []game) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback(context.Background()) //nolint:errcheck // no-op after commit

	if err := checkAgainstDictionaries(ctx, tx, games); err != nil {
		return err
	}

	for from := 0; from < len(games); from += batchSize {
		to := min(from+batchSize, len(games))
		chunk := games[from:to]

		batch := &pgx.Batch{}
		for _, g := range chunk {
			batch.Queue(upsertGameQuery,
				g.ID, g.Type, g.Name, g.Description,
				g.YearPublished, g.MinPlayers, g.MaxPlayers, g.PlayingTime, g.MinPlayTime, g.MaxPlayTime, g.MinAge,
				g.Mechanics, g.Categories, g.Expansions,
				g.UsersRated, g.Average, g.BayesAverage, g.StdDev, g.Median, g.Owned,
				g.Subranks,
			)
		}

		results := tx.SendBatch(ctx, batch)
		for _, g := range chunk {
			if _, err := results.Exec(); err != nil {
				_ = results.Close()
				return upsertError(g, err)
			}
		}
		if err := results.Close(); err != nil {
			return fmt.Errorf("close batch: %w", err)
		}
	}

	if _, err := tx.Exec(ctx, syncSequenceQuery); err != nil {
		return fmt.Errorf("sync id sequence: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	return nil
}

func upsertError(g game, err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return fmt.Errorf("game %d %q conflicts with an existing game (names must be unique; "+
			"is the same name stored under a different id?): %w", g.ID, g.Name, err)
	}

	return fmt.Errorf("upsert game %d %q: %w", g.ID, g.Name, err)
}
