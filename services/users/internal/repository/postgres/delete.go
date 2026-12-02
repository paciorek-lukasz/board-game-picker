package postgres

import (
	"context"
	"fmt"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/repository"
)

// One statement tells apart "no such user" (not found) from "already archived"
// (found, not archived now) and from the actual archiving (found and archived now).
const archiveUserQuery = `
	with target as (
		select u.id, u.is_active from users u where %s for update
	), archived as (
		update users set is_active = false
		where id in (select id from target where is_active)
		returning id
	)
	select exists (select 1 from target), exists (select 1 from archived)`

func (repo *postgresRepository) ArchiveUser(ctx context.Context, ref domain.UserRef) (bool, error) {
	refCondition, refValue := userRefCondition(ref)

	var userFound, archivedNow bool
	if err := repo.pool.QueryRow(ctx, fmt.Sprintf(archiveUserQuery, refCondition), refValue).Scan(&userFound, &archivedNow); err != nil {
		return false, fmt.Errorf("archive user %s: %w", describeUserRef(ref), err)
	}
	if !userFound {
		return false, fmt.Errorf("user %s: %w", describeUserRef(ref), repository.ErrNotFound)
	}

	return archivedNow, nil
}
