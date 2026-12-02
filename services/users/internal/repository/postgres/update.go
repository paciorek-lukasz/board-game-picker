package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/repository"
)

// A nil argument leaves the column as it is (coalesce keeps the stored value).
const updateUserQuery = `
	update users u set
		display_name = coalesce($2, u.display_name),
		bio          = coalesce($3, u.bio),
		country      = coalesce($4, u.country),
		is_active    = coalesce($5, u.is_active)
	where `

func (repo *postgresRepository) UpdateUser(ctx context.Context, ref domain.UserRef, userUpdate *domain.UserUpdate) (*domain.User, error) {
	if userUpdate == nil {
		return nil, fmt.Errorf("update user %s: nil update", describeUserRef(ref))
	}

	refCondition, refValue := userRefCondition(ref)

	rows, err := repo.pool.Query(ctx, updateUserQuery+refCondition+` returning `+userColumns,
		refValue, userUpdate.DisplayName, userUpdate.Bio, userUpdate.Country, userUpdate.IsActive)
	if err != nil {
		return nil, fmt.Errorf("update user %s: %w", describeUserRef(ref), err)
	}

	updatedRow, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[userRow])
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return nil, fmt.Errorf("user %s: %w", describeUserRef(ref), repository.ErrNotFound)
	case err != nil:
		return nil, fmt.Errorf("update user %s: %w", describeUserRef(ref), err)
	}

	return updatedRow.toDomain(), nil
}
