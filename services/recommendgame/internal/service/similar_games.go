package service

import (
	"context"
	"fmt"
	"slices"

	"golang.org/x/sync/errgroup"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/scoring"
)

const (
	// gamesPerPage is the largest page of the catalog.
	gamesPerPage = 500
	// maxPagesAtOnce limits how many pages one request asks the catalog for at the same time.
	maxPagesAtOnce = 4
	// maxSimilarGames is how many similar games an answer has at most.
	maxSimilarGames = 10
)

// GetSimilarGames returns the base games most like the given one. Every base game that shares a
// category with it is compared.
func (service *Service) GetSimilarGames(ctx context.Context, gameID int64) ([]domain.Game, error) {
	if gameID <= 0 {
		return nil, newBadRequestError([]*errdetails.BadRequest_FieldViolation{{
			Field:       "game_id",
			Description: fmt.Sprintf("game_id is required and must be greater than 0, got %d", gameID),
		}})
	}

	ctx, cancel := context.WithTimeout(ctx, service.requestTimeout)
	defer cancel()

	found, _, err := service.games.GetGames(ctx, domain.GameQuery{IDs: []int64{gameID}, Limit: 1})
	if err != nil {
		return nil, toDependencyError(ctx, err, "get the game")
	}
	if len(found) == 0 {
		return nil, status.Error(codes.NotFound, "game not found")
	}
	base := found[0]

	// no categories would mean no condition: the whole catalog
	if len(base.Categories) == 0 {
		return nil, nil
	}

	candidates, err := service.allGames(ctx, domain.GameQuery{
		Types:      []string{domain.GameTypeBoardGame},
		Categories: base.Categories,
		Limit:      gamesPerPage,
	})
	if err != nil {
		return nil, toDependencyError(ctx, err, "get the games sharing a category")
	}

	return scoring.RankBySimilarity(base, candidates, maxSimilarGames), nil
}

// allGames reads every page of a query: the first one tells how many there are, the others are
// asked for at the same time. A failure of any page fails the whole read, because an answer
// computed from a part of the games would look right and be wrong.
func (service *Service) allGames(ctx context.Context, query domain.GameQuery) ([]domain.Game, error) {
	firstPage, total, err := service.games.GetGames(ctx, query)
	if err != nil {
		return nil, err
	}

	pageCount := max(1, int((total+int64(query.Limit)-1)/int64(query.Limit)))
	pages := make([][]domain.Game, pageCount)
	pages[0] = firstPage

	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(maxPagesAtOnce)
	for pageNumber := 1; pageNumber < pageCount; pageNumber++ {
		pageQuery := query
		pageQuery.Offset = int32(pageNumber) * query.Limit
		group.Go(func() error {
			games, _, err := service.games.GetGames(groupCtx, pageQuery)
			pages[pageNumber] = games
			return err
		})
	}
	if err := group.Wait(); err != nil {
		return nil, err
	}

	return withoutRepeatedGames(slices.Concat(pages...)), nil
}

// withoutRepeatedGames keeps the first occurrence of every game: a change in the catalog while
// it is read page by page can show a game twice.
func withoutRepeatedGames(games []domain.Game) []domain.Game {
	seen := make(map[int64]bool, len(games))
	return slices.DeleteFunc(games, func(game domain.Game) bool {
		repeated := seen[game.ID]
		seen[game.ID] = true
		return repeated
	})
}
