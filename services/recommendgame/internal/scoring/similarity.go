package scoring

import (
	"cmp"
	"slices"

	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
)

// feature is a mechanic or a category of a game. The kind keeps a mechanic and a category of
// the same name apart.
type feature struct {
	isCategory bool
	name       string
}

type comparedGame struct {
	game   domain.Game
	common int // features both games have
	all    int // features either game has
}

// RankBySimilarity returns at most limit games like base, most similar first: by the share of
// the features of both games that they have in common (Jaccard index), then by bayes average,
// then by id. Games with nothing in common, and base itself, are left out.
func RankBySimilarity(base domain.Game, candidates []domain.Game, limit int) []domain.Game {
	baseFeatures := featuresOf(base)

	var similar []comparedGame
	for _, candidate := range candidates {
		if candidate.ID == base.ID {
			continue
		}
		features := featuresOf(candidate)
		common := 0
		for oneFeature := range features {
			if baseFeatures[oneFeature] {
				common++
			}
		}
		if common > 0 {
			similar = append(similar, comparedGame{game: candidate, common: common, all: len(baseFeatures) + len(features) - common})
		}
	}

	slices.SortFunc(similar, func(first, second comparedGame) int {
		return cmp.Or(
			// second.common/second.all against first.common/first.all, without rounding
			cmp.Compare(second.common*first.all, first.common*second.all),
			cmp.Compare(second.game.Stats.BayesAverage, first.game.Stats.BayesAverage),
			cmp.Compare(first.game.ID, second.game.ID),
		)
	})

	similar = similar[:min(len(similar), limit)]
	ranked := make([]domain.Game, 0, len(similar))
	for _, compared := range similar {
		ranked = append(ranked, compared.game)
	}
	return ranked
}

func featuresOf(game domain.Game) map[feature]bool {
	features := make(map[feature]bool, len(game.Mechanics)+len(game.Categories))
	for _, mechanic := range game.Mechanics {
		features[feature{name: mechanic}] = true
	}
	for _, category := range game.Categories {
		features[feature{isCategory: true, name: category}] = true
	}
	return features
}
