package service

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/repository"
)

const (
	maxUsernameFragmentLength = maxUsernameLength // a longer fragment cannot match any username
	maxCountryFilters         = 20
)

func (service *Service) GetUsers(ctx context.Context, request *domain.GetUsersRequest) (*domain.GetUsersResponse, error) {
	if request == nil {
		return nil, invalidArgument("missing request")
	}
	if err := validatePaging(request.Limit, request.Offset); err != nil {
		return nil, err
	}
	if err := validateUserFilters(request); err != nil {
		return nil, err
	}

	// the filters are used exactly as given
	foundUsers, total, err := service.userRepository.GetUsers(ctx, &repository.UserFilters{
		UsernameContains: request.UsernameContains,
		Countries:        request.Countries,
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

// validateUserFilters rejects malformed or absurdly large filters. It never changes them.
func validateUserFilters(request *domain.GetUsersRequest) error {
	if err := validateWellFormedText("username filter", request.UsernameContains); err != nil {
		return err
	}
	if length := utf8.RuneCountInString(request.UsernameContains); length > maxUsernameFragmentLength {
		return invalidArgument(fmt.Sprintf("username filter is too long: %d characters, at most %d (no username is longer)", length, maxUsernameFragmentLength))
	}

	if len(request.Countries) > maxCountryFilters {
		return invalidArgument(fmt.Sprintf("too many country filters: %d, at most %d", len(request.Countries), maxCountryFilters))
	}
	for _, country := range request.Countries {
		if err := validateWellFormedText("country filter", country); err != nil {
			return err
		}
		if err := validateTextLength("country filter", country, maxCountryLength); err != nil {
			return err
		}
	}

	return nil
}

// validateWellFormedText rejects what the database cannot store: invalid UTF-8 and NUL bytes.
func validateWellFormedText(fieldName string, text string) error {
	if !utf8.ValidString(text) {
		return invalidArgument(fieldName + " is not valid UTF-8")
	}
	if strings.ContainsRune(text, 0) {
		return invalidArgument(fieldName + " must not contain a NUL byte")
	}
	return nil
}
