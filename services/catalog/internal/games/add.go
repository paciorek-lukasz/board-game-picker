package games

import (
	"context"
	"errors"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
)

var (
	ErrInvalidRequest = errors.New("invalid or missing request")
	ErrInvalidName    = errors.New("game name is required")
)

func (s *Service) AddGame(ctx context.Context, req *domain.AddGameRequest) (*domain.AddGameResponse, error) {
	if req == nil {
		return nil, status.Errorf(codes.InvalidArgument, "%v", ErrInvalidRequest)
	}

	if strings.TrimSpace(req.Name) == "" {
		return nil, status.Errorf(codes.InvalidArgument, "%v", ErrInvalidName)
	}

	if err := s.checkAttributes(ctx, req.Categories, req.Mechanics); err != nil {
		return nil, err
	}

	game, err := s.postgresRepository.AddGame(ctx, req)
	if err != nil {
		return nil, toStatusError(err, "failed to add game to storage")
	}

	return game, nil
}
