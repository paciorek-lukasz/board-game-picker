package service

import (
	"context"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
)

func (service *Service) AddUser(ctx context.Context, newUser *domain.NewUser) (*domain.User, error) {
	if newUser == nil {
		return nil, invalidArgument("missing request")
	}

	username, err := trimAndValidateUsername(newUser.Username)
	if err != nil {
		return nil, err
	}
	displayName, err := trimAndValidateText("display name", newUser.DisplayName, maxDisplayNameLength)
	if err != nil {
		return nil, err
	}
	bio, err := trimAndValidateText("bio", newUser.Bio, maxBioLength)
	if err != nil {
		return nil, err
	}
	country, err := trimAndValidateText("country", newUser.Country, maxCountryLength)
	if err != nil {
		return nil, err
	}

	storedUser, err := service.userRepository.AddUser(ctx, &domain.NewUser{
		Username: username, DisplayName: displayName, Bio: bio, Country: country,
	})
	if err != nil {
		return nil, toStatusError(err, "failed to add user to storage")
	}

	return storedUser, nil
}
