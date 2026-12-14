package service

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf8"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/repository"
)

const (
	minPasswordLength = 8
	maxPasswordLength = 128
)

var errAccountExists = status.Error(codes.AlreadyExists, "a user with this username already exists")

// Register creates the account and signs the user in. It can be repeated: when an earlier
// call created the user in the users service and failed afterwards, this one stores the
// credentials of that user.
func (service *Service) Register(ctx context.Context, username, password, displayName string) (*domain.SignedIn, error) {
	if length := utf8.RuneCountInString(password); length < minPasswordLength || length > maxPasswordLength {
		return nil, status.Errorf(codes.InvalidArgument, "password must have %d-%d characters, got %d",
			minPasswordLength, maxPasswordLength, length)
	}
	if err := validateLookupUsername(username); err != nil {
		return nil, err
	}

	switch _, err := service.repository.GetCredentialsByUsername(ctx, username); {
	case err == nil:
		return nil, errAccountExists
	case !errors.Is(err, repository.ErrNotFound):
		return nil, toStatusError(err, "look up credentials")
	}

	// hashed before the user is created: a busy hasher must not leave a user without credentials
	passwordHash, err := service.hasher.Hash(ctx, password)
	if err != nil {
		return nil, toStatusError(err, "hash password")
	}

	account, err := service.addOrFindUser(ctx, username, displayName)
	if err != nil {
		return nil, err
	}

	err = service.repository.CreateCredentials(ctx, &domain.Credentials{
		UserID: account.UserID, Username: account.Username, PasswordHash: passwordHash, Role: domain.RoleUser,
	})
	if errors.Is(err, repository.ErrAlreadyExists) {
		return nil, errAccountExists
	}
	if err != nil {
		return nil, toStatusError(err, "store credentials")
	}

	return service.startSession(ctx, account.UserID, domain.RoleUser)
}

// addOrFindUser creates the user, or finds the one that already has the username. The caller
// has checked that the username has no credentials. An archived user is not handed over.
func (service *Service) addOrFindUser(ctx context.Context, username, displayName string) (*domain.Account, error) {
	account, err := service.users.AddUser(ctx, username, displayName)
	if err == nil {
		return account, nil
	}
	if !errors.Is(err, domain.ErrUsernameTaken) {
		return nil, toStatusError(err, "add user")
	}

	account, err = service.users.GetUserByUsername(ctx, username)
	if err != nil {
		return nil, toStatusError(err, fmt.Sprintf("find the existing user %q", username))
	}
	if !account.IsActive {
		return nil, errAccountExists
	}
	return account, nil
}
