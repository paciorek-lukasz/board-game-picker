//go:build integration

package postgres

import (
	"context"
	"reflect"
	"testing"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/repository"
)

func gameIDs(games []*domain.Game) []int64 {
	ids := make([]int64, 0, len(games))
	for _, g := range games {
		ids = append(ids, g.ID)
	}
	return ids
}

// Known games (see seedKnownGames): 1 Catan, 2 Pandemic, 3 Wingspan, 4 Dixit,
// 5 Catan: Seafarers (expansion), 6 Mystery Box (nothing known).
func TestIntegration_GetGames_Filters(t *testing.T) {
	repo := NewPostgresRepository(newTestPool(t))
	seedKnownGames(t, repo.pool)

	tests := []struct {
		name    string
		filters repository.GameFilters
		want    []int64
	}{
		{name: "no filters returns everything", filters: repository.GameFilters{}, want: []int64{1, 2, 3, 4, 5, 6}},
		{name: "name contains is case-insensitive", filters: repository.GameFilters{NameContains: "catan"}, want: []int64{1, 5}},
		{name: "type expansion", filters: repository.GameFilters{Types: []string{"boardgameexpansion"}}, want: []int64{5}},
		{name: "type boardgame", filters: repository.GameFilters{Types: []string{"boardgame"}}, want: []int64{1, 2, 3, 4, 6}},
		{name: "supports at least 5 players", filters: repository.GameFilters{MinPlayers: 5}, want: []int64{3, 4}},
		{name: "supports at most 2 players", filters: repository.GameFilters{MaxPlayers: 2}, want: []int64{2, 3}},
		{name: "supports 3 to 4 players", filters: repository.GameFilters{MinPlayers: 3, MaxPlayers: 4}, want: []int64{1, 2, 3, 4, 5}},
		{name: "fits in 60 minutes", filters: repository.GameFilters{PlayingTimeMax: 60}, want: []int64{2, 4}},
		{name: "minimum age at most 8", filters: repository.GameFilters{MinAge: 8}, want: []int64{2, 4, 6}},
		{name: "mechanics must all match", filters: repository.GameFilters{Mechanics: []string{"Dice Rolling", "Trading"}}, want: []int64{1, 5}},
		{name: "single mechanic", filters: repository.GameFilters{Mechanics: []string{"Dice Rolling"}}, want: []int64{1, 3, 5}},
		{name: "mechanics from different games match nothing", filters: repository.GameFilters{Mechanics: []string{"Storytelling", "Trading"}}, want: []int64{}},
		{name: "any of the categories", filters: repository.GameFilters{Categories: []string{"Card Game", "Medical"}}, want: []int64{2, 3, 4}},
		{name: "minimum bayes average", filters: repository.GameFilters{MinBayesAverage: 7.5}, want: []int64{2, 3}},
		{name: "minimum number of ratings", filters: repository.GameFilters{MinUsersRated: 5000}, want: []int64{1, 2, 3}},
		{name: "filters combine with AND", filters: repository.GameFilters{Mechanics: []string{"Dice Rolling"}, MinPlayers: 5}, want: []int64{3}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			games, total, err := repo.GetGames(context.Background(), &tt.filters)
			if err != nil {
				t.Fatalf("GetGames() error = %v", err)
			}

			if got := gameIDs(games); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ids = %v, want %v", got, tt.want)
			}
			if total != int64(len(tt.want)) {
				t.Errorf("total = %d, want %d", total, len(tt.want))
			}
		})
	}
}
