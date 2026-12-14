// Package service holds the business rules of the auth service (ADR 0003). It answers with
// gRPC status errors and does not know about protobuf messages or SQL.
package service

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"time"

	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/password"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/repository"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/token"
)

const (
	refreshTokenLifetime = 7 * 24 * time.Hour
	sessionLifetime      = 30 * 24 * time.Hour
)

// Users is the users service, where the profiles live.
type Users interface {
	// AddUser creates a profile. ErrUsernameTaken, InvalidInputError, ErrUsersUnavailable.
	AddUser(ctx context.Context, username, displayName string) (*domain.Account, error)
	// GetUser and GetUserByUsername return ErrUserNotFound or ErrUsersUnavailable.
	GetUser(ctx context.Context, userID int64) (*domain.Account, error)
	GetUserByUsername(ctx context.Context, username string) (*domain.Account, error)
}

type Service struct {
	repository repository.Repository
	users      Users
	hasher     *password.Hasher
	issuer     *token.Issuer
	now        func() time.Time
	logger     *slog.Logger
	// decoyHash is verified against when there is no such account, so that the answer takes
	// as long as for a wrong password.
	decoyHash string
}

func New(authRepository repository.Repository, users Users, hasher *password.Hasher, issuer *token.Issuer,
	now func() time.Time, logger *slog.Logger) (*Service, error) {
	decoyHash, err := hasher.Hash(context.Background(), rand.Text())
	if err != nil {
		return nil, fmt.Errorf("prepare the decoy hash: %w", err)
	}
	return &Service{
		repository: authRepository, users: users, hasher: hasher, issuer: issuer,
		now: now, logger: logger, decoyHash: decoyHash,
	}, nil
}

// startSession signs the user in: a new session with its first refresh token.
func (service *Service) startSession(ctx context.Context, userID int64, role domain.Role) (*domain.SignedIn, error) {
	now := service.now()
	tokens, refreshTokenHash, err := service.newTokens(userID, role, now)
	if err != nil {
		return nil, internalError("create tokens", err)
	}
	err = service.repository.CreateSession(ctx, &domain.NewSession{
		UserID:           userID,
		SessionExpiresAt: now.Add(sessionLifetime),
		Token:            domain.NewRefreshToken{Hash: refreshTokenHash, ExpiresAt: now.Add(refreshTokenLifetime)},
	})
	if err != nil {
		return nil, toStatusError(err, "create session")
	}
	return &domain.SignedIn{UserID: userID, Tokens: tokens}, nil
}

func (service *Service) newTokens(userID int64, role domain.Role, now time.Time) (domain.Tokens, []byte, error) {
	accessToken, expiresAt, err := service.issuer.AccessToken(userID, role, now)
	if err != nil {
		return domain.Tokens{}, nil, err
	}
	refreshToken, refreshTokenHash, err := token.NewRefreshToken()
	if err != nil {
		return domain.Tokens{}, nil, err
	}
	return domain.Tokens{AccessToken: accessToken, AccessTokenExpiresAt: expiresAt, RefreshToken: refreshToken}, refreshTokenHash, nil
}
