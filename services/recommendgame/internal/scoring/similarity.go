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

// similarity is the Jaccard index of two games, kept as a fraction to compare without rounding.
type similarity struct {
	common int // features both games have
	all    int // features either game has
}

// compare is positive when first is the greater share.
func (first similarity) compare(second similarity) int {
	return cmp.Compare(first.common*second.all, second.common*first.all)
}

type comparedGame struct {
	game       domain.Game
	similarity similarity
}

// RankBySimilarity returns at most limit games like base, most similar first. It is
// RankByClosest with one game.
func RankBySimilarity(base domain.Game, candidates []domain.Game, limit int) []domain.Game {
	return RankByClosest([]domain.Game{base}, candidates, limit)
}

// RankByClosest returns at most limit games like any of the liked ones, most similar first: by
// the share of features a game has in common with the closest liked game (Jaccard index), then
// by bayes average, then by id. Games with nothing in common with all of them, and the liked
// games themselves, are left out.
func RankByClosest(liked, candidates []domain.Game, limit int) []domain.Game {
	isLiked := make(map[int64]bool, len(liked))
	likedFeatures := make([]map[feature]bool, len(liked))
	for position, game := range liked {
		isLiked[game.ID] = true
		likedFeatures[position] = featuresOf(game)
	}

	var similar []comparedGame
	for _, candidate := range candidates {
		if isLiked[candidate.ID] {
			continue
		}
		if closest := closestSimilarity(featuresOf(candidate), likedFeatures); closest.common > 0 {
			similar = append(similar, comparedGame{game: candidate, similarity: closest})
		}
	}

	slices.SortFunc(similar, func(first, second comparedGame) int {
		return cmp.Or(
			second.similarity.compare(first.similarity),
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

func closestSimilarity(features map[feature]bool, others []map[feature]bool) similarity {
	closest := similarity{common: 0, all: 1}
	for _, other := range others {
		common := 0
		for oneFeature := range features {
			if other[oneFeature] {
				common++
			}
		}
		if common == 0 {
			continue
		}
		if shared := (similarity{common: common, all: len(features) + len(other) - common}); shared.compare(closest) > 0 {
			closest = shared
		}
	}
	return closest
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
