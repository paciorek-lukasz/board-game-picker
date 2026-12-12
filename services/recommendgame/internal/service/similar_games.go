package service

import (
	"context"
	"fmt"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
)

const (
	// gamesPerPage is the largest page of the catalog.
	gamesPerPage = 500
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

	return service.gamesLike(ctx, []domain.Game{base}, nil)
}
