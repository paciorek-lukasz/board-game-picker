package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/repository"
)

const insertUserQuery = `
	insert into users as u (username, display_name, bio, country)
	values ($1, $2, $3, $4)
	returning ` + userColumns

func (repo *postgresRepository) AddUser(ctx context.Context, newUser *domain.NewUser) (*domain.User, error) {
	if newUser == nil {
		return nil, fmt.Errorf("add user: nil request")
	}

	rows, err := repo.pool.Query(ctx, insertUserQuery, newUser.Username, newUser.DisplayName, newUser.Bio, newUser.Country)
	if err != nil {
		return nil, translateInsertUserError(newUser.Username, err)
	}

	insertedRow, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[userRow])
	if err != nil {
		return nil, translateInsertUserError(newUser.Username, err)
	}

	return insertedRow.toDomain(), nil
}

func translateInsertUserError(username string, err error) error {
	if isUniqueViolation(err) {
		return fmt.Errorf("user %q: %w", username, repository.ErrAlreadyExists)
	}
	return fmt.Errorf("insert user %q: %w", username, err)
}
