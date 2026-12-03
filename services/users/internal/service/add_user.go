package service

import (
	"context"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
)

func (service *Service) AddUser(ctx context.Context, newUser *domain.NewUser) (*domain.User, error) {
	if newUser == nil {
		return nil, invalidArgument("missing request")
	}

	if err := validateUsername(newUser.Username); err != nil {
		return nil, err
	}
	if err := validateSingleLineText("display name", newUser.DisplayName, maxDisplayNameLength); err != nil {
		return nil, err
	}
	if err := validateMultiLineText("bio", newUser.Bio, maxBioLength); err != nil {
		return nil, err
	}
	if err := validateSingleLineText("country", newUser.Country, maxCountryLength); err != nil {
		return nil, err
	}

	// the profile is stored exactly as the client sent it
	storedUser, err := service.userRepository.AddUser(ctx, newUser)
	if err != nil {
		return nil, toStatusError(err, "failed to add user to storage")
	}

	return storedUser, nil
}
