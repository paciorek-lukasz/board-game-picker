package games

import (
	"context"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *Service) AddGame(ctx context.Context, req *domain.AddGameRequest) (*domain.AddGameResponse, error) {
	game, err := s.postgresRepository.AddGame(ctx, req)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to add game to storage: %v", err)
	}

	return game, nil
}
