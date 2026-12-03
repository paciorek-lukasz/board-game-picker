package service

import (
	"context"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
)

func (service *Service) UpdateUser(ctx context.Context, ref domain.UserRef, userUpdate *domain.UserUpdate) (*domain.User, error) {
	normalizedRef, err := validateUserRef(ref)
	if err != nil {
		return nil, err
	}

	if userUpdate == nil || (userUpdate.DisplayName == nil && userUpdate.Bio == nil && userUpdate.Country == nil && userUpdate.IsActive == nil) {
		return nil, invalidArgument("nothing to update")
	}

	if userUpdate.DisplayName != nil {
		if err := validateSingleLineText("display name", *userUpdate.DisplayName, maxDisplayNameLength); err != nil {
			return nil, err
		}
	}
	if userUpdate.Bio != nil {
		if err := validateMultiLineText("bio", *userUpdate.Bio, maxBioLength); err != nil {
			return nil, err
		}
	}
	if userUpdate.Country != nil {
		if err := validateSingleLineText("country", *userUpdate.Country, maxCountryLength); err != nil {
			return nil, err
		}
	}

	updatedUser, err := service.userRepository.UpdateUser(ctx, normalizedRef, userUpdate)
	if err != nil {
		return nil, toStatusError(err, "failed to update user in storage")
	}

	return updatedUser, nil
}
