package service

import (
	"context"
	"strings"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/repository"
)

func (service *Service) GetUsers(ctx context.Context, request *domain.GetUsersRequest) (*domain.GetUsersResponse, error) {
	if request == nil {
		return nil, invalidArgument("missing request")
	}
	if err := validatePaging(request.Limit, request.Offset); err != nil {
		return nil, err
	}

	foundUsers, total, err := service.userRepository.GetUsers(ctx, &repository.UserFilters{
		UsernameContains: strings.TrimSpace(request.UsernameContains),
		Countries:        trimAndDropEmpty(request.Countries),
		IsActive:         request.IsActive,
		Limit:            request.Limit,
		Offset:           request.Offset,
		SortBy:           request.SortBy,
		SortOrder:        request.SortOrder,
	})
	if err != nil {
		return nil, toStatusError(err, "failed to get users from storage")
	}

	return &domain.GetUsersResponse{Users: foundUsers, Total: total}, nil
}

// trimAndDropEmpty returns the values without surrounding whitespace and without the empty
// ones; nil when nothing is left.
func trimAndDropEmpty(values []string) []string {
	var trimmedValues []string
	for _, value := range values {
		if trimmedValue := strings.TrimSpace(value); trimmedValue != "" {
			trimmedValues = append(trimmedValues, trimmedValue)
		}
	}
	return trimmedValues
}
