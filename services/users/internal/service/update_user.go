package service

import (
	"context"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
)

func (service *Service) UpdateUser(ctx context.Context, ref domain.UserRef, userUpdate *domain.UserUpdate) (*domain.User, error) {
	normalizedRef, err := normalizeUserRef(ref)
	if err != nil {
		return nil, err
	}

	if userUpdate == nil || (userUpdate.DisplayName == nil && userUpdate.Bio == nil && userUpdate.Country == nil && userUpdate.IsActive == nil) {
		return nil, invalidArgument("nothing to update")
	}

	normalizedUpdate := &domain.UserUpdate{IsActive: userUpdate.IsActive}
	if normalizedUpdate.DisplayName, err = trimAndValidateOptionalText("display name", userUpdate.DisplayName, maxDisplayNameLength); err != nil {
		return nil, err
	}
	if normalizedUpdate.Bio, err = trimAndValidateOptionalText("bio", userUpdate.Bio, maxBioLength); err != nil {
		return nil, err
	}
	if normalizedUpdate.Country, err = trimAndValidateOptionalText("country", userUpdate.Country, maxCountryLength); err != nil {
		return nil, err
	}

	updatedUser, err := service.userRepository.UpdateUser(ctx, normalizedRef, normalizedUpdate)
	if err != nil {
		return nil, toStatusError(err, "failed to update user in storage")
	}

	return updatedUser, nil
}
