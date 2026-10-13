package games

import (
	"context"
	"errors"
	"fmt"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
)

var (
	ErrInvalidID = errors.New("invalid or missing id")
)

func (s *Service) GetGame(ctx context.Context, id domain.GameID) (*domain.GetGameResponse, error) {
	if !id.Valid() {
		return nil, fmt.Errorf("%w: %d", ErrInvalidID, id)
	}

	game, err := s.postgresRepository.GetGame(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get game from storage: %w", err)
	}

	return &domain.GetGameResponse{
		Game: game,
	}, nil
}
