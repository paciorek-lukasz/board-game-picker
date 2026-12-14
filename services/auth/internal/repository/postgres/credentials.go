package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/repository"
)

const credentialsColumns = `user_id, username, password_hash, role`

const insertCredentialsQuery = `insert into credentials (` + credentialsColumns + `) values ($1, $2, $3, $4)`

func (repo *postgresRepository) CreateCredentials(ctx context.Context, credentials *domain.Credentials) error {
	return repo.writeCredentials(ctx, insertCredentialsQuery, credentials)
}

func (repo *postgresRepository) writeCredentials(ctx context.Context, query string, credentials *domain.Credentials) error {
	_, err := repo.pool.Exec(ctx, query,
		credentials.UserID, credentials.Username, credentials.PasswordHash, credentials.Role)
	if isUniqueViolation(err) {
		return fmt.Errorf("credentials of user %d: %w", credentials.UserID, repository.ErrAlreadyExists)
	}
	if err != nil {
		return fmt.Errorf("write credentials of user %d: %w", credentials.UserID, err)
	}
	return nil
}

func (repo *postgresRepository) GetCredentialsByUsername(ctx context.Context, username string) (*domain.Credentials, error) {
	return repo.getCredentials(ctx, `lower(username) = lower($1)`, username)
}

func (repo *postgresRepository) getCredentials(ctx context.Context, condition string, value any) (*domain.Credentials, error) {
	var found domain.Credentials
	err := repo.pool.QueryRow(ctx, `select `+credentialsColumns+` from credentials where `+condition, value).
		Scan(&found.UserID, &found.Username, &found.PasswordHash, &found.Role)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("credentials: %w", repository.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("select credentials: %w", err)
	}
	return &found, nil
}

const saveCredentialsQuery = insertCredentialsQuery + `
	on conflict (user_id) do update set
		username = excluded.username,
		password_hash = excluded.password_hash,
		role = excluded.role`

func (repo *postgresRepository) SaveCredentials(ctx context.Context, credentials *domain.Credentials) error {
	return repo.writeCredentials(ctx, saveCredentialsQuery, credentials)
}

func (repo *postgresRepository) GetCredentialsByUserID(ctx context.Context, userID int64) (*domain.Credentials, error) {
	return repo.getCredentials(ctx, `user_id = $1`, userID)
}

func (repo *postgresRepository) SetRole(ctx context.Context, userID int64, role domain.Role) error {
	commandTag, err := repo.pool.Exec(ctx, `update credentials set role = $2 where user_id = $1`, userID, role)
	if err != nil {
		return fmt.Errorf("set role of user %d: %w", userID, err)
	}
	if commandTag.RowsAffected() == 0 {
		return fmt.Errorf("credentials of user %d: %w", userID, repository.ErrNotFound)
	}
	return nil
}
