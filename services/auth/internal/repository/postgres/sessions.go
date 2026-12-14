package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/repository"
)

const insertSessionQuery = `
	with new_session as (
		insert into sessions (user_id, expires_at) values ($1, $2)
		returning id, expires_at
	)
	insert into refresh_tokens (token_hash, session_id, expires_at)
	select $3, id, least($4, expires_at) from new_session`

func (repo *postgresRepository) CreateSession(ctx context.Context, newSession *domain.NewSession) error {
	_, err := repo.pool.Exec(ctx, insertSessionQuery,
		newSession.UserID, newSession.SessionExpiresAt, newSession.Token.Hash, newSession.Token.ExpiresAt)
	if err != nil {
		return fmt.Errorf("insert session of user %d: %w", newSession.UserID, err)
	}
	return nil
}

const findRefreshTokenQuery = `
	select s.user_id from refresh_tokens t
	join sessions s on s.id = t.session_id
	where t.token_hash = $1`

func (repo *postgresRepository) FindRefreshToken(ctx context.Context, tokenHash []byte) (int64, error) {
	var userID int64
	err := repo.pool.QueryRow(ctx, findRefreshTokenQuery, tokenHash).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("refresh token: %w", repository.ErrNotFound)
	}
	if err != nil {
		return 0, fmt.Errorf("select refresh token: %w", err)
	}
	return userID, nil
}

// The session row is the lock of a session: rotations and the deletion of one session happen
// one after another, so no new token can slip into a session that is being ended.
const lockSessionOfTokenQuery = `
	select s.id from refresh_tokens t
	join sessions s on s.id = t.session_id
	where t.token_hash = $1
	for update of s`

// Read after the lock is held, so that it shows what the previous holder of the lock did.
const refreshTokenStateQuery = `select used_at is not null, expires_at from refresh_tokens where token_hash = $1`

const insertNextTokenQuery = `
	insert into refresh_tokens (token_hash, session_id, expires_at)
	select $1, id, least($2, expires_at) from sessions where id = $3`

func (repo *postgresRepository) RotateRefreshToken(ctx context.Context, usedHash []byte, next *domain.NewRefreshToken, now time.Time) error {
	tokenReused := false
	err := pgx.BeginFunc(ctx, repo.pool, func(transaction pgx.Tx) error {
		var sessionID int64
		if err := transaction.QueryRow(ctx, lockSessionOfTokenQuery, usedHash).Scan(&sessionID); err != nil {
			return err
		}

		var used bool
		var expiresAt time.Time
		if err := transaction.QueryRow(ctx, refreshTokenStateQuery, usedHash).Scan(&used, &expiresAt); err != nil {
			return err
		}
		// reuse is judged before expiry: an old used token shows a theft just as well
		if used {
			tokenReused = true // returning nil, so that the deletion is committed
			_, err := transaction.Exec(ctx, `delete from sessions where id = $1`, sessionID)
			return err
		}
		if !now.Before(expiresAt) {
			return repository.ErrTokenExpired
		}

		if _, err := transaction.Exec(ctx, `update refresh_tokens set used_at = $2 where token_hash = $1`, usedHash, now); err != nil {
			return err
		}
		_, err := transaction.Exec(ctx, insertNextTokenQuery, next.Hash, next.ExpiresAt, sessionID)
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return fmt.Errorf("refresh token: %w", repository.ErrNotFound)
	case err != nil:
		return fmt.Errorf("rotate refresh token: %w", err)
	case tokenReused:
		return repository.ErrTokenReused
	}
	return nil
}

const deleteSessionQuery = `
	delete from sessions
	where id = (select session_id from refresh_tokens where token_hash = $1)`

func (repo *postgresRepository) DeleteSession(ctx context.Context, tokenHash []byte) error {
	if _, err := repo.pool.Exec(ctx, deleteSessionQuery, tokenHash); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// A token never outlives its session, so a session past its end has no usable token either.
const deleteDeadSessionsQuery = `
	delete from sessions s
	where not exists (
		select 1 from refresh_tokens t
		where t.session_id = s.id and t.used_at is null and t.expires_at > $1
	)`

func (repo *postgresRepository) DeleteDeadSessions(ctx context.Context, now time.Time) (int64, error) {
	commandTag, err := repo.pool.Exec(ctx, deleteDeadSessionsQuery, now)
	if err != nil {
		return 0, fmt.Errorf("delete dead sessions: %w", err)
	}
	return commandTag.RowsAffected(), nil
}
