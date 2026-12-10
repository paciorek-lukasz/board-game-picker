// Package scoring orders games. It is pure: no calls to other services.
package scoring

import (
	"cmp"
	"slices"

	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
)

// RankByPreferences returns at most limit games, best first: by the number of preferred
// mechanics and categories a game has, then by bayes average, then by id. The input is not
// changed.
func RankByPreferences(games []domain.Game, mechanics, categories []string, limit int) []domain.Game {
	preferredMechanics, preferredCategories := asSet(mechanics), asSet(categories)
	matchedPreferences := func(game domain.Game) int {
		return countIn(game.Mechanics, preferredMechanics) + countIn(game.Categories, preferredCategories)
	}

	ranked := slices.Clone(games)
	slices.SortFunc(ranked, func(first, second domain.Game) int {
		return cmp.Or(
			cmp.Compare(matchedPreferences(second), matchedPreferences(first)),
			cmp.Compare(second.Stats.BayesAverage, first.Stats.BayesAverage),
			cmp.Compare(first.ID, second.ID),
		)
	})

	return ranked[:min(len(ranked), limit)]
}

func asSet(values []string) map[string]bool {
	set := make(map[string]bool, len(values))
	for _, value := range values {
		set[value] = true
	}
	return set
}

func countIn(values []string, set map[string]bool) int {
	count := 0
	for _, value := range values {
		if set[value] {
			count++
		}
	}
	return count
}
