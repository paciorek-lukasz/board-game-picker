package service

import (
	"context"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
)

// DeleteUser archives the user (is_active = false) and keeps the profile and the shelf.
// The result is true only when the user was active before the call.
func (service *Service) DeleteUser(ctx context.Context, ref domain.UserRef) (bool, error) {
	normalizedRef, err := normalizeUserRef(ref)
	if err != nil {
		return false, err
	}

	archivedNow, err := service.userRepository.ArchiveUser(ctx, normalizedRef)
	if err != nil {
		return false, toStatusError(err, "failed to archive user in storage")
	}

	return archivedNow, nil
}
