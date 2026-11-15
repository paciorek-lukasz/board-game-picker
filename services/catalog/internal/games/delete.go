package games

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/repository"
)

func (s *Service) DeleteGame(ctx context.Context, id domain.GameID) (*domain.DeleteGameResponse, error) {
	if !id.Valid() {
		return nil, status.Errorf(codes.InvalidArgument, "%v: %d", ErrInvalidID, id)
	}

	if err := s.postgresRepository.DeleteGame(ctx, id); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, status.Errorf(codes.NotFound, "game not found: %v", err)
		}

		return nil, status.Errorf(codes.Internal, "failed to delete game from storage: %v", err)
	}

	return &domain.DeleteGameResponse{Deleted: true}, nil
}
