package scoring

import (
	"reflect"
	"slices"
	"testing"

	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
)

func ratedGame(id int64, bayesAverage float64, mechanics, categories []string) domain.Game {
	return domain.Game{ID: id, Mechanics: mechanics, Categories: categories, Stats: domain.GameStats{BayesAverage: bayesAverage}}
}

func idsOf(games []domain.Game) []int64 {
	ids := []int64{}
	for _, game := range games {
		ids = append(ids, game.ID)
	}
	return ids
}

func TestRankByPreferences(t *testing.T) {
	deck, economic := []string{"Deck Building"}, []string{"Economic"}
	// A matches two preferences, B and C one, D none
	games := []domain.Game{
		ratedGame(4, 8.4, nil, nil),
		ratedGame(3, 7.5, nil, economic),
		ratedGame(1, 7.1, deck, economic),
		ratedGame(2, 8.3, deck, nil),
	}

	tests := []struct {
		name       string
		games      []domain.Game
		mechanics  []string
		categories []string
		limit      int
		want       []int64
	}{
		{name: "more matched preferences first, then the better rating", games: games, mechanics: deck, categories: economic, limit: 10, want: []int64{1, 2, 3, 4}},
		{name: "without preferences by rating", games: games, limit: 10, want: []int64{4, 2, 3, 1}},
		{name: "a repeated preference counts once", games: games, mechanics: []string{"Deck Building", "Deck Building"}, categories: economic, limit: 10, want: []int64{1, 2, 3, 4}},
		{name: "equal games by id", games: []domain.Game{ratedGame(9, 7, nil, nil), ratedGame(5, 7, nil, nil)}, limit: 10, want: []int64{5, 9}},
		{name: "cut to the limit", games: games, limit: 2, want: []int64{4, 2}},
		{name: "no games", games: nil, mechanics: deck, limit: 10, want: []int64{}},
		{name: "a mechanic does not match a category of the same name", games: []domain.Game{ratedGame(1, 7, nil, deck), ratedGame(2, 6, deck, nil)}, mechanics: deck, limit: 10, want: []int64{2, 1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := slices.Clone(tt.games)

			got := RankByPreferences(tt.games, tt.mechanics, tt.categories, tt.limit)

			if !reflect.DeepEqual(idsOf(got), tt.want) {
				t.Errorf("ids = %v, want %v", idsOf(got), tt.want)
			}
			if !reflect.DeepEqual(tt.games, before) {
				t.Errorf("the input was reordered: %v", idsOf(tt.games))
			}
		})
	}
}
