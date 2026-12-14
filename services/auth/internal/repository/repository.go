// Package repository defines the storage of the auth service.
package repository

import (
	"context"
	"errors"
	"time"

	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/domain"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrAlreadyExists = errors.New("already exists")
	// ErrTokenExpired: the refresh token, or with it the whole session, is too old.
	ErrTokenExpired = errors.New("refresh token expired")
	// ErrTokenReused: the refresh token had already been used, so its session has been ended.
	ErrTokenReused = errors.New("refresh token reused")
)

type Repository interface {
	// CreateCredentials stores the credentials of a user that has none. ErrAlreadyExists: the
	// user or the username (case-insensitively) already has credentials.
	CreateCredentials(ctx context.Context, credentials *domain.Credentials) error
	// GetCredentialsByUsername ignores letter case. ErrNotFound: no credentials.
	GetCredentialsByUsername(ctx context.Context, username string) (*domain.Credentials, error)
	// GetCredentialsByUserID returns ErrNotFound when the user has no credentials.
	GetCredentialsByUserID(ctx context.Context, userID int64) (*domain.Credentials, error)
	// SaveCredentials creates the credentials or replaces those of the same user, so that the
	// seeding can be repeated. ErrAlreadyExists: the username belongs to another user.
	SaveCredentials(ctx context.Context, credentials *domain.Credentials) error
	// SetRole returns ErrNotFound when the user has no credentials.
	SetRole(ctx context.Context, userID int64, role domain.Role) error

	// CreateSession stores a new session with its first refresh token.
	CreateSession(ctx context.Context, newSession *domain.NewSession) error
	// FindRefreshToken tells whose token it is, without using it up. Used and expired tokens
	// are found too: RotateRefreshToken judges them. ErrNotFound: no such token.
	FindRefreshToken(ctx context.Context, tokenHash []byte) (userID int64, err error)
	// RotateRefreshToken uses up a token and stores the next one of the same session, which
	// expires no later than the session does. Of parallel calls with one token at most one
	// succeeds. ErrNotFound: no such token. ErrTokenExpired: too old. ErrTokenReused: used
	// before; the whole session is deleted.
	RotateRefreshToken(ctx context.Context, usedHash []byte, next *domain.NewRefreshToken, now time.Time) error
	// DeleteSession deletes the session the token belongs to. An unknown token is not an error.
	DeleteSession(ctx context.Context, tokenHash []byte) error
	// DeleteDeadSessions deletes the sessions that no token can refresh any more. A living
	// session keeps its used tokens, so that their reuse is still recognised.
	DeleteDeadSessions(ctx context.Context, now time.Time) (deleted int64, err error)
}
