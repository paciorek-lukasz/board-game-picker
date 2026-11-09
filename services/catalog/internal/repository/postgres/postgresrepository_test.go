package postgres

import (
	"reflect"
	"testing"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
)

func TestGameRowToDomain(t *testing.T) {
	row := gameRow{
		ID:            42,
		Type:          "boardgame",
		Name:          "Brass: Birmingham",
		Description:   "Economy game",
		YearPublished: 2018,
		MinPlayers:    2,
		MaxPlayers:    4,
		PlayingTime:   120,
		MinPlayTime:   90,
		MaxPlayTime:   150,
		MinAge:        14,
		Mechanics:     []string{"Hand Management"},
		Categories:    []string{"Economic"},
		Expansions:    []string{"Expansion Pack 1"},
		UsersRated:    1000,
		Average:       8.5,
		BayesAverage:  8.1,
		StdDev:        1.2,
		Median:        8.4,
		Owned:         25000,
		Subranks:      []domain.Subrank{{Name: "strategygames_rank", Value: 1}},
	}

	want := &domain.Game{
		ID:            42,
		Type:          "boardgame",
		Name:          "Brass: Birmingham",
		Description:   "Economy game",
		YearPublished: 2018,
		MinPlayers:    2,
		MaxPlayers:    4,
		PlayingTime:   120,
		MinPlayTime:   90,
		MaxPlayTime:   150,
		MinAge:        14,
		Mechanics:     []string{"Hand Management"},
		Categories:    []string{"Economic"},
		Expansions:    []string{"Expansion Pack 1"},
		Stats: domain.Stats{
			UsersRated:   1000,
			Average:      8.5,
			BayesAverage: 8.1,
			StdDev:       1.2,
			Median:       8.4,
			Owned:        25000,
		},
		Subranks: []domain.Subrank{{Name: "strategygames_rank", Value: 1}},
	}

	if got := row.toDomain(); !reflect.DeepEqual(got, want) {
		t.Fatalf("toDomain() = %#v, want %#v", got, want)
	}
}

func TestGameRowToDomain_ZeroValue(t *testing.T) {
	got := gameRow{}.toDomain()

	if got == nil {
		t.Fatal("toDomain() returned nil")
	}
	if got.ID != 0 || got.Stats != (domain.Stats{}) {
		t.Fatalf("toDomain() of zero row = %#v, want zero game", got)
	}
}
