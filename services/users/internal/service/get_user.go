package service

import (
	"context"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/repository"
)

func (service *Service) GetUser(ctx context.Context, request *domain.GetUserRequest) (*domain.GetUserResponse, error) {
	if request == nil {
		return nil, invalidArgument("missing request")
	}

	ref, err := normalizeUserRef(request.Ref)
	if err != nil {
		return nil, err
	}

	if !request.IncludeShelf {
		foundUser, err := service.userRepository.GetUser(ctx, ref)
		if err != nil {
			return nil, toStatusError(err, "failed to get user from storage")
		}
		return &domain.GetUserResponse{User: foundUser}, nil
	}

	if err := validatePaging(request.ShelfLimit, request.ShelfOffset); err != nil {
		return nil, err
	}

	// one snapshot: the user, the shelf page and the shelf total are consistent with each other
	foundUser, shelfPage, shelfTotal, err := service.userRepository.GetUserWithShelf(ctx, ref,
		&repository.ShelfFilters{Limit: request.ShelfLimit, Offset: request.ShelfOffset})
	if err != nil {
		return nil, toStatusError(err, "failed to get user with the shelf from storage")
	}

	return &domain.GetUserResponse{User: foundUser, Shelf: shelfPage, ShelfTotal: shelfTotal}, nil
}
