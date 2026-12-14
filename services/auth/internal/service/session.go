package service

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/repository"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/token"
)

var (
	errSignInAgain          = status.Error(codes.Unauthenticated, "the refresh token cannot be used, sign in again")
	errRefreshTokenRequired = status.Error(codes.InvalidArgument, "refresh_token is required")
)

// Refresh exchanges a refresh token for a new pair. The account is checked first, so that the
// token is not used up when the check fails.
func (service *Service) Refresh(ctx context.Context, refreshToken string) (*domain.Tokens, error) {
	if refreshToken == "" {
		return nil, errRefreshTokenRequired
	}
	usedHash := token.HashRefreshToken(refreshToken)

	userID, err := service.repository.FindRefreshToken(ctx, usedHash)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, errSignInAgain
	}
	if err != nil {
		return nil, toStatusError(err, "find refresh token")
	}
	if err := service.requireActiveAccount(ctx, userID, errSignInAgain); err != nil {
		return nil, err
	}
	// the role is read on every refresh, so that a change reaches the next access token
	credentials, err := service.repository.GetCredentialsByUserID(ctx, userID)
	if err != nil {
		return nil, toStatusError(err, "look up credentials")
	}

	now := service.now()
	tokens, nextHash, err := service.newTokens(userID, credentials.Role, now)
	if err != nil {
		return nil, internalError("create tokens", err)
	}
	err = service.repository.RotateRefreshToken(ctx, usedHash,
		&domain.NewRefreshToken{Hash: nextHash, ExpiresAt: now.Add(refreshTokenLifetime)}, now)
	switch {
	case errors.Is(err, repository.ErrTokenReused):
		service.logger.WarnContext(ctx, "a used refresh token was presented again, the session is ended", "user_id", userID)
		return nil, errSignInAgain
	case errors.Is(err, repository.ErrNotFound), errors.Is(err, repository.ErrTokenExpired):
		return nil, errSignInAgain
	case err != nil:
		return nil, toStatusError(err, "rotate refresh token")
	}
	return &tokens, nil
}

// Logout ends the session of the token. An unknown token is not an error.
func (service *Service) Logout(ctx context.Context, refreshToken string) error {
	if refreshToken == "" {
		return errRefreshTokenRequired
	}
	if err := service.repository.DeleteSession(ctx, token.HashRefreshToken(refreshToken)); err != nil {
		return toStatusError(err, "delete session")
	}
	return nil
}

// SetRole changes the role of an account. It does not check who is asking: the gateway lets
// only admins call it.
func (service *Service) SetRole(ctx context.Context, userID int64, role domain.Role) error {
	if userID <= 0 {
		return status.Error(codes.InvalidArgument, "user_id must be positive")
	}
	if role != domain.RoleUser && role != domain.RoleAdmin {
		return status.Error(codes.InvalidArgument, "role must be user or admin")
	}
	err := service.repository.SetRole(ctx, userID, role)
	if errors.Is(err, repository.ErrNotFound) {
		return status.Error(codes.NotFound, "no account with this user_id")
	}
	if err != nil {
		return toStatusError(err, "set role")
	}
	return nil
}
