//go:build integration

package postgres

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/repository"
)

func TestIntegration_GameLifecycle(t *testing.T) {
	ctx := context.Background()
	repo := NewPostgresRepository(newTestPool(t))

	// add
	added, err := repo.AddGame(ctx, &domain.AddGameRequest{
		Type: "boardgame", Name: "Carcassonne", Description: "Tile placement",
		YearPublished: 2000, MinPlayers: 2, MaxPlayers: 5,
		PlayingTime: 45, MinPlayTime: 30, MaxPlayTime: 60, MinAge: 7,
		Mechanics: []string{"Tile Placement"}, Categories: []string{"Medieval"}, Expansions: []string{"Inns & Cathedrals"},
	})
	if err != nil {
		t.Fatalf("AddGame() error = %v", err)
	}

	want := &domain.Game{
		ID: added.Game.ID, Type: "boardgame", Name: "Carcassonne", Description: "Tile placement",
		YearPublished: 2000, MinPlayers: 2, MaxPlayers: 5,
		PlayingTime: 45, MinPlayTime: 30, MaxPlayTime: 60, MinAge: 7,
		Mechanics: []string{"Tile Placement"}, Categories: []string{"Medieval"}, Expansions: []string{"Inns & Cathedrals"},
		Subranks: []domain.Subrank{},
	}
	if added.Game.ID <= 0 {
		t.Fatalf("AddGame() assigned id %d, want a positive id", added.Game.ID)
	}
	if !reflect.DeepEqual(added.Game, want) {
		t.Errorf("AddGame() game =\n%+v\nwant\n%+v", added.Game, want)
	}

	// get
	got, err := repo.GetGame(ctx, domain.GameID(added.Game.ID))
	if err != nil {
		t.Fatalf("GetGame() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("GetGame() =\n%+v\nwant\n%+v", got, want)
	}

	// update (including statistics and subranks)
	changed := *want
	changed.Name = "Carcassonne (2nd ed.)"
	changed.MaxPlayers = 6
	changed.Mechanics = []string{"Tile Placement", "Area Control"}
	changed.Stats = domain.Stats{UsersRated: 1234, Average: 7.4, BayesAverage: 7.2, StdDev: 1.1, Median: 7.5, Owned: 9999}
	changed.Subranks = []domain.Subrank{{Name: "familygames_rank", Value: 12}}

	updated, err := repo.UpdateGame(ctx, &changed)
	if err != nil {
		t.Fatalf("UpdateGame() error = %v", err)
	}
	if !reflect.DeepEqual(updated, &changed) {
		t.Errorf("UpdateGame() =\n%+v\nwant\n%+v", updated, &changed)
	}

	reread, err := repo.GetGame(ctx, domain.GameID(added.Game.ID))
	if err != nil {
		t.Fatalf("GetGame() after update error = %v", err)
	}
	if !reflect.DeepEqual(reread, &changed) {
		t.Errorf("GetGame() after update =\n%+v\nwant\n%+v", reread, &changed)
	}

	// delete
	if err := repo.DeleteGame(ctx, domain.GameID(added.Game.ID)); err != nil {
		t.Fatalf("DeleteGame() error = %v", err)
	}
	if _, err := repo.GetGame(ctx, domain.GameID(added.Game.ID)); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetGame() after delete error = %v, want ErrNotFound", err)
	}
	if err := repo.DeleteGame(ctx, domain.GameID(added.Game.ID)); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("second DeleteGame() error = %v, want ErrNotFound", err)
	}
}

func TestIntegration_MissingGame(t *testing.T) {
	ctx := context.Background()
	repo := NewPostgresRepository(newTestPool(t))

	if _, err := repo.GetGame(ctx, 999); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetGame() error = %v, want ErrNotFound", err)
	}
	if _, err := repo.UpdateGame(ctx, &domain.Game{ID: 999, Type: "boardgame", Name: "Ghost"}); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("UpdateGame() error = %v, want ErrNotFound", err)
	}
	if err := repo.DeleteGame(ctx, 999); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("DeleteGame() error = %v, want ErrNotFound", err)
	}
}

func TestIntegration_NamesAreUnique(t *testing.T) {
	ctx := context.Background()
	repo := NewPostgresRepository(newTestPool(t))

	first, err := repo.AddGame(ctx, &domain.AddGameRequest{Type: "boardgame", Name: "Azul"})
	if err != nil {
		t.Fatalf("AddGame() error = %v", err)
	}
	second, err := repo.AddGame(ctx, &domain.AddGameRequest{Type: "boardgame", Name: "Splendor"})
	if err != nil {
		t.Fatalf("AddGame() error = %v", err)
	}

	if _, err := repo.AddGame(ctx, &domain.AddGameRequest{Type: "boardgame", Name: "Azul"}); !errors.Is(err, repository.ErrAlreadyExists) {
		t.Errorf("AddGame() with a taken name error = %v, want ErrAlreadyExists", err)
	}

	taken := *second.Game
	taken.Name = "Azul"
	if _, err := repo.UpdateGame(ctx, &taken); !errors.Is(err, repository.ErrAlreadyExists) {
		t.Errorf("UpdateGame() to a taken name error = %v, want ErrAlreadyExists", err)
	}

	// saving a game under its own name is not a conflict
	same := *first.Game
	same.Description = "now with a description"
	if _, err := repo.UpdateGame(ctx, &same); err != nil {
		t.Errorf("UpdateGame() keeping its own name error = %v", err)
	}
}

func TestIntegration_UnknownValuesAreStoredAsNull(t *testing.T) {
	ctx := context.Background()
	pool := newTestPool(t)
	repo := NewPostgresRepository(pool)

	added, err := repo.AddGame(ctx, &domain.AddGameRequest{Type: "boardgame", Name: "Barely Known"})
	if err != nil {
		t.Fatalf("AddGame() error = %v", err)
	}

	var yearIsNull, minPlayersIsNull, playingTimeIsNull bool
	err = pool.QueryRow(ctx,
		`select year_published is null, min_players is null, playing_time is null from games where id = $1`,
		added.Game.ID).Scan(&yearIsNull, &minPlayersIsNull, &playingTimeIsNull)
	if err != nil {
		t.Fatal(err)
	}
	if !yearIsNull || !minPlayersIsNull || !playingTimeIsNull {
		t.Errorf("unknown numbers should be NULL in the database, got year=%v minPlayers=%v playingTime=%v",
			yearIsNull, minPlayersIsNull, playingTimeIsNull)
	}

	got, err := repo.GetGame(ctx, domain.GameID(added.Game.ID))
	if err != nil {
		t.Fatalf("GetGame() error = %v", err)
	}
	if got.YearPublished != 0 || got.MinPlayers != 0 || got.PlayingTime != 0 {
		t.Errorf("NULLs should read back as 0, got %+v", got)
	}
	if len(got.Mechanics) != 0 || len(got.Categories) != 0 || len(got.Expansions) != 0 || len(got.Subranks) != 0 {
		t.Errorf("collections should read back empty, got %+v", got)
	}
}
