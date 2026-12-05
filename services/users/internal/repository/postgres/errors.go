package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/repository"
)

// uniqueViolationCode is the PostgreSQL SQLSTATE for a unique constraint violation.
const uniqueViolationCode = "23505"

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == uniqueViolationCode
}

// userNotFoundError wraps repository.ErrNotFound with the user that was looked up.
func userNotFoundError(ref domain.UserRef) error {
	return fmt.Errorf("user %s: %w", describeUserRef(ref), repository.ErrNotFound)
}

// errorForUnusableUser is for the statements that report whether the user exists and is active
// (the shelf writes): nil when the user can be written to, otherwise ErrNotFound for a missing
// user or ErrUserArchived for an archived one.
func errorForUnusableUser(ref domain.UserRef, userFound, userActive bool) error {
	switch {
	case !userFound:
		return userNotFoundError(ref)
	case !userActive:
		return fmt.Errorf("user %s: %w", describeUserRef(ref), repository.ErrUserArchived)
	default:
		return nil
	}
}

// beginSnapshot starts a read-only REPEATABLE READ transaction, so that several queries (a
// page and its total, a user and its shelf) see the same data even if it changes in between.
// Call release when done: a read-only transaction loses nothing by the rollback, and
// WithoutCancel frees the connection even when the request was canceled.
func (repo *postgresRepository) beginSnapshot(ctx context.Context) (snapshotTx pgx.Tx, release func(), err error) {
	snapshotTx, err = repo.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, nil, fmt.Errorf("begin read transaction: %w", err)
	}
	return snapshotTx, func() { _ = snapshotTx.Rollback(context.WithoutCancel(ctx)) }, nil
}
