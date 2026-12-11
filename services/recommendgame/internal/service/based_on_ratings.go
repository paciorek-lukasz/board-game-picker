package service

import (
	"context"
	"slices"

	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/scoring"
)

const (
	// defaultMinRating is the lowest rating of a liked game when the request names none.
	defaultMinRating = 7
	// minLikedGames is how many liked games a recommendation needs.
	minLikedGames = 3
)

// GetBasedOnRatings returns base games like the ones the user rated high, none of them on the
// shelf. Every base game that shares a category with a liked one is compared.
func (service *Service) GetBasedOnRatings(ctx context.Context, request *domain.BasedOnRatingsRequest) ([]domain.Game, error) {
	if err := validateBasedOnRatingsRequest(request); err != nil {
		return nil, err
	}
	minRating := int32(defaultMinRating)
	if request.MinRating != nil {
		minRating = *request.MinRating
	}

	ctx, cancel := context.WithTimeout(ctx, service.requestTimeout)
	defer cancel()

	shelf, err := service.shelves.GetShelf(ctx, request.UserID, domain.ShelfSectionAll)
	if err != nil {
		return nil, toDependencyError(ctx, err, "get the shelf of the user")
	}

	likedIDs := gamesRatedAtLeast(shelf, minRating)
	if len(likedIDs) < minLikedGames {
		return nil, notEnoughRatingsError(len(likedIDs), minRating)
	}

	liked, err := service.gamesByID(ctx, likedIDs)
	if err != nil {
		return nil, toDependencyError(ctx, err, "get the liked games")
	}
	// the catalog may no longer have some of them
	if len(liked) < minLikedGames {
		return nil, notEnoughRatingsError(len(liked), minRating)
	}

	categories := categoriesOf(liked)
	// no categories would mean no condition: the whole catalog
	if len(categories) == 0 {
		return nil, nil
	}

	candidates, err := service.allGames(ctx, domain.GameQuery{
		Types:      []string{domain.GameTypeBoardGame},
		Categories: categories,
		Limit:      gamesPerPage,
	})
	if err != nil {
		return nil, toDependencyError(ctx, err, "get the games sharing a category")
	}

	return scoring.RankByClosest(liked, withoutShelfGames(candidates, shelf), maxRecommendations), nil
}

func gamesRatedAtLeast(shelf []domain.ShelfItem, minRating int32) []int64 {
	var gameIDs []int64
	for _, item := range shelf {
		if item.Rating >= minRating {
			gameIDs = append(gameIDs, item.GameID)
		}
	}
	return gameIDs
}

// gamesByID reads the games in batches the catalog accepts. Unknown ids are missing from the
// result.
func (service *Service) gamesByID(ctx context.Context, gameIDs []int64) ([]domain.Game, error) {
	var games []domain.Game
	for batch := range slices.Chunk(gameIDs, gamesPerPage) {
		found, _, err := service.games.GetGames(ctx, domain.GameQuery{IDs: batch, Limit: int32(len(batch))})
		if err != nil {
			return nil, err
		}
		games = append(games, found...)
	}
	return games, nil
}

// categoriesOf lists every category of the games once, in alphabetical order.
func categoriesOf(games []domain.Game) []string {
	var categories []string
	for _, game := range games {
		categories = append(categories, game.Categories...)
	}
	slices.Sort(categories)
	return slices.Compact(categories)
}
