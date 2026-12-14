package service

import (
	"context"
	"errors"
	"unicode/utf8"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/repository"
)

var (
	errWrongCredentials = status.Error(codes.Unauthenticated, "wrong username or password")
	errAccountArchived  = status.Error(codes.PermissionDenied, "the account is archived")
)

// Login checks the password and starts a new session. Other sessions keep working.
func (service *Service) Login(ctx context.Context, username, password string) (*domain.SignedIn, error) {
	if err := validateLookupUsername(username); err != nil {
		return nil, err
	}
	if password == "" || utf8.RuneCountInString(password) > domain.MaxPasswordLength {
		return nil, status.Errorf(codes.InvalidArgument, "password must have 1-%d characters", domain.MaxPasswordLength)
	}

	credentials, err := service.repository.GetCredentialsByUsername(ctx, username)
	accountFound := err == nil
	passwordHash := service.decoyHash
	switch {
	case accountFound:
		passwordHash = credentials.PasswordHash
	case !errors.Is(err, repository.ErrNotFound):
		return nil, toStatusError(err, "look up credentials")
	}

	matches, err := service.hasher.Verify(ctx, password, passwordHash)
	if err != nil {
		return nil, toStatusError(err, "verify password")
	}
	if !accountFound || !matches {
		return nil, errWrongCredentials
	}

	if err := service.requireActiveAccount(ctx, credentials.UserID, errWrongCredentials); err != nil {
		return nil, err
	}
	return service.startSession(ctx, credentials.UserID, credentials.Role)
}

// requireActiveAccount asks the users service whether the account may sign in. noSuchUser is
// the answer when the user is not there any more.
func (service *Service) requireActiveAccount(ctx context.Context, userID int64, noSuchUser error) error {
	account, err := service.users.GetUser(ctx, userID)
	switch {
	case errors.Is(err, domain.ErrUserNotFound):
		return noSuchUser
	case err != nil:
		return toStatusError(err, "check the user")
	case !account.IsActive:
		return errAccountArchived
	}
	return nil
}
