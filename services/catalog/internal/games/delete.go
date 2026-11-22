package games

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
)

func (s *Service) DeleteGame(ctx context.Context, id domain.GameID) (*domain.DeleteGameResponse, error) {
	if !id.Valid() {
		return nil, status.Errorf(codes.InvalidArgument, "%v: %d", ErrInvalidID, id)
	}

	if err := s.postgresRepository.DeleteGame(ctx, id); err != nil {
		return nil, toStatusError(err, "failed to delete game from storage")
	}

	return &domain.DeleteGameResponse{Deleted: true}, nil
}
