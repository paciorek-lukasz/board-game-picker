//go:build integration

package main

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

const catalogMigrationsDirectory = "../../services/catalog/migrations"

// newConnectionToEmptyCatalogDatabase creates a catalog database in the shared PostgreSQL
// container and applies the migration files of the catalog service.
func newConnectionToEmptyCatalogDatabase(t *testing.T) *pgx.Conn {
	t.Helper()
	ctx := context.Background()

	admin := newConnectionToEmptyUsersDatabase(t) // starts the container
	for _, statement := range []string{`drop database if exists catalog`, `create database catalog`} {
		if _, err := admin.Exec(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}

	config := admin.Config().Copy()
	config.Database = "catalog"
	conn, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })

	migrationFiles, err := filepath.Glob(filepath.Join(catalogMigrationsDirectory, "*.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(migrationFiles)
	for _, migrationFile := range migrationFiles {
		migrationSQL, err := os.ReadFile(migrationFile)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Exec(ctx, string(migrationSQL)); err != nil {
			t.Fatalf("%s: %v", migrationFile, err)
		}
	}

	return conn
}

func countGames(t *testing.T, conn *pgx.Conn) int {
	t.Helper()
	var count int
	if err := conn.QueryRow(context.Background(), `select count(*) from games`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestIntegration_LoadGames_TheSampleFixturePassesTheCheck(t *testing.T) {
	conn := newConnectionToEmptyCatalogDatabase(t)
	file, err := os.Open("../games_fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	games, err := parseGames(file)
	if err != nil {
		t.Fatal(err)
	}

	if err := load(context.Background(), conn, games); err != nil {
		t.Fatalf("load: %v", err)
	}

	if got := countGames(t, conn); got != len(games) {
		t.Errorf("games in the table = %d, want %d", got, len(games))
	}
}

func TestIntegration_LoadGames_AnUnknownValueLoadsNothing(t *testing.T) {
	conn := newConnectionToEmptyCatalogDatabase(t)
	games := []game{
		{ID: 1, Type: "boardgame", Name: "Fine", Categories: []string{"Party"}, Mechanics: []string{}, Expansions: []string{}, Subranks: "[]"},
		{ID: 2, Type: "boardgame", Name: "Broken", Categories: []string{"Nope"}, Mechanics: []string{}, Expansions: []string{}, Subranks: "[]"},
	}

	err := load(context.Background(), conn, games)

	if err == nil || !strings.Contains(err.Error(), `unknown category "Nope"`) {
		t.Errorf("err = %v, want the unknown category named", err)
	}
	if got := countGames(t, conn); got != 0 {
		t.Errorf("games in the table = %d, want 0", got)
	}
}
