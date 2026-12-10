package games

import (
	"context"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
)

// UpdateGame applies a partial update: only fields set in the request
// (non-nil pointers, non-empty slices) overwrite the stored game.
func (s *Service) UpdateGame(ctx context.Context, req *domain.UpdateGameRequest) (*domain.UpdateGameResponse, error) {
	if req == nil {
		return nil, status.Errorf(codes.InvalidArgument, "%v", ErrInvalidRequest)
	}

	id := domain.GameID(req.ID)
	if !id.Valid() {
		return nil, status.Errorf(codes.InvalidArgument, "%v: %d", ErrInvalidID, id)
	}

	if req.Name != nil && strings.TrimSpace(*req.Name) == "" {
		return nil, status.Errorf(codes.InvalidArgument, "%v", ErrInvalidName)
	}

	if err := s.checkAttributes(ctx, req.Categories, req.Mechanics); err != nil {
		return nil, err
	}

	game, err := s.postgresRepository.GetGame(ctx, id)
	if err != nil {
		return nil, toStatusError(err, "failed to get game from storage")
	}

	applyGameUpdate(game, req)

	updated, err := s.postgresRepository.UpdateGame(ctx, game)
	if err != nil {
		return nil, toStatusError(err, "failed to update game in storage")
	}

	return &domain.UpdateGameResponse{Game: updated}, nil
}

func applyGameUpdate(game *domain.Game, req *domain.UpdateGameRequest) {
	if req.Type != nil {
		game.Type = *req.Type
	}
	if req.Name != nil {
		game.Name = *req.Name
	}
	if req.Description != nil {
		game.Description = *req.Description
	}

	setInt(&game.YearPublished, req.YearPublished)
	setInt(&game.MinPlayers, req.MinPlayers)
	setInt(&game.MaxPlayers, req.MaxPlayers)
	setInt(&game.PlayingTime, req.PlayingTime)
	setInt(&game.MinPlayTime, req.MinPlayTime)
	setInt(&game.MaxPlayTime, req.MaxPlayTime)
	setInt(&game.MinAge, req.MinAge)

	// A repeated proto field can't distinguish "unset" from "empty",
	// so an empty slice leaves the stored value unchanged.
	if len(req.Mechanics) > 0 {
		game.Mechanics = req.Mechanics
	}
	if len(req.Categories) > 0 {
		game.Categories = req.Categories
	}
	if len(req.Expansions) > 0 {
		game.Expansions = req.Expansions
	}
}

func setInt(dst *int, src *int32) {
	if src != nil {
		*dst = int(*src)
	}
}
