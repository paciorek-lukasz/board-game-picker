package service

import (
	"context"

	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/scoring"
)

// gamesLike returns at most maxRecommendations base games like any of the liked ones, most
// similar first. Only the base games that share a category with a liked game are compared,
// and none of the excluded ones is returned.
//
// The comparison is made on the index of the catalog, so the catalog is asked only for the
// games of the answer.
func (service *Service) gamesLike(ctx context.Context, liked []domain.Game, excluded map[int64]bool) ([]domain.Game, error) {
	snapshot, err := service.index.Snapshot(ctx)
	if err != nil {
		return nil, toDependencyError(ctx, err, "read the games of the catalog")
	}

	likedProfiles := make([]scoring.Profile, 0, len(liked))
	for _, game := range liked {
		likedProfiles = append(likedProfiles, snapshot.Dictionary.ProfileOf(game))
	}

	release, err := service.ranking.Acquire(ctx)
	if err != nil {
		return nil, toDependencyError(ctx, err, "wait to compare the games")
	}
	ranked := scoring.RankClosest(scoring.Query{
		Liked:        likedProfiles,
		Candidates:   snapshot.Profiles,
		Limit:        maxRecommendations,
		CategoryMask: snapshot.Dictionary.CategoryMaskOf(likedProfiles),
		Excluded:     excluded,
	})
	release()
	if len(ranked) == 0 {
		return nil, nil
	}

	rankedIDs := make([]int64, 0, len(ranked))
	for _, profile := range ranked {
		rankedIDs = append(rankedIDs, profile.GameID)
	}
	found, err := service.gamesByID(ctx, rankedIDs)
	if err != nil {
		return nil, toDependencyError(ctx, err, "get the games of the answer")
	}
	return inOrderOf(rankedIDs, found), nil
}

// inOrderOf puts the games in the order of the ids. A game that is not among them is left out:
// it left the catalog after the index was read.
func inOrderOf(gameIDs []int64, games []domain.Game) []domain.Game {
	byID := make(map[int64]domain.Game, len(games))
	for _, game := range games {
		byID[game.ID] = game
	}
	ordered := make([]domain.Game, 0, len(gameIDs))
	for _, gameID := range gameIDs {
		if game, found := byID[gameID]; found {
			ordered = append(ordered, game)
		}
	}
	return ordered
}
