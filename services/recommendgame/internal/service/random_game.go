package service

import (
	"context"
	"slices"

	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
)

// maxIDsPerQuery is the largest list of ids the catalog accepts in one query.
const maxIDsPerQuery = 500

// GetRandomGameForTonight draws one of the user's owned base games that meet the conditions.
// Every such game has the same chance.
func (service *Service) GetRandomGameForTonight(ctx context.Context, request *domain.RandomGameRequest) (*domain.Game, error) {
	if err := validateRandomGameRequest(request); err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, service.requestTimeout)
	defer cancel()

	shelf, err := service.shelves.GetShelf(ctx, request.UserID, domain.ShelfSectionOwned)
	if err != nil {
		return nil, toDependencyError(ctx, err, "get owned games of the user")
	}

	ownedIDs := distinctGameIDs(shelf)
	if len(ownedIDs) == 0 {
		return nil, noOwnedGamesError()
	}

	matching, err := service.gamesMeetingTheConditions(ctx, ownedIDs, request)
	if err != nil {
		return nil, toDependencyError(ctx, err, "get the owned games from the catalog")
	}
	if len(matching) == 0 {
		return nil, noMatchingGamesError(len(ownedIDs), request)
	}

	return &matching[service.pickIndex(len(matching))], nil
}

// distinctGameIDs lists every game of the shelf once, so that a repeated entry (possible when
// the shelf changes while it is read page by page) does not raise the chance of a game.
func distinctGameIDs(shelf []domain.ShelfItem) []int64 {
	ids := make([]int64, 0, len(shelf))
	for _, item := range shelf {
		ids = append(ids, item.GameID)
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

func (service *Service) gamesMeetingTheConditions(ctx context.Context, ownedIDs []int64, request *domain.RandomGameRequest) ([]domain.Game, error) {
	var matching []domain.Game

	for batch := range slices.Chunk(ownedIDs, maxIDsPerQuery) {
		query := domain.GameQuery{
			IDs:   batch,
			Types: []string{domain.GameTypeBoardGame},
			Limit: int32(len(batch)),
		}
		if request.PlayersCount != nil {
			// supports at least and at most this many players: min_players <= count <= max_players
			query.MinPlayers, query.MaxPlayers = *request.PlayersCount, *request.PlayersCount
		}
		if request.PlayingTimeMax != nil {
			query.PlayingTimeMax = *request.PlayingTimeMax
		}

		games, _, err := service.games.GetGames(ctx, query)
		if err != nil {
			return nil, err
		}
		matching = append(matching, games...)
	}

	return matching, nil
}
