// Package seed gives the users of the sample data their credentials and creates the first
// admin (ADR 0003). It can be repeated.
package seed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/password"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/repository"
)

// AdminUsername is the name of the first admin.
const AdminUsername = "admin"

const adminDisplayName = "Administrator"

// Users is the users service.
type Users interface {
	AddUser(ctx context.Context, username, displayName string) (*domain.Account, error)
	GetUser(ctx context.Context, userID int64) (*domain.Account, error)
	GetUserByUsername(ctx context.Context, username string) (*domain.Account, error)
}

// Passwords of the accounts to set up.
type Passwords struct {
	Demo  string // shared by the users of the file
	Admin string
}

type fixtureUser struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

// Run gives every user of the fixture the demo password and sets up the admin. Everything is
// checked before the first write. It returns the number of demo accounts.
func Run(ctx context.Context, fixture io.Reader, passwords Passwords, authRepository repository.Repository,
	users Users, hasher *password.Hasher) (int, error) {
	if err := checkPasswordLength("AUTH_SEED_DEMO_PASSWORD", passwords.Demo); err != nil {
		return 0, err
	}
	if err := checkPasswordLength("AUTH_SEED_ADMIN_PASSWORD", passwords.Admin); err != nil {
		return 0, err
	}
	fixtureUsers, err := readUsers(fixture)
	if err != nil {
		return 0, err
	}
	if err := checkUsersAreLoaded(ctx, users, fixtureUsers); err != nil {
		return 0, err
	}
	if err := checkAdminNameIsFree(ctx, authRepository, users); err != nil {
		return 0, err
	}

	for _, demoUser := range fixtureUsers {
		if err := saveCredentials(ctx, authRepository, hasher, demoUser.ID, demoUser.Username, passwords.Demo, domain.RoleUser); err != nil {
			return 0, err
		}
	}

	admin, err := users.AddUser(ctx, AdminUsername, adminDisplayName)
	if errors.Is(err, domain.ErrUsernameTaken) {
		admin, err = users.GetUserByUsername(ctx, AdminUsername)
	}
	if err != nil {
		return 0, fmt.Errorf("add the admin to users: %w", err)
	}
	if err := saveCredentials(ctx, authRepository, hasher, admin.UserID, admin.Username, passwords.Admin, domain.RoleAdmin); err != nil {
		return 0, err
	}
	return len(fixtureUsers), nil
}

func checkPasswordLength(variable, secret string) error {
	if length := utf8.RuneCountInString(secret); length < domain.MinPasswordLength || length > domain.MaxPasswordLength {
		return fmt.Errorf("%s must have %d-%d characters, got %d", variable, domain.MinPasswordLength, domain.MaxPasswordLength, length)
	}
	return nil
}

func readUsers(fixture io.Reader) ([]fixtureUser, error) {
	var file struct {
		Users []fixtureUser `json:"users"`
	}
	if err := json.NewDecoder(fixture).Decode(&file); err != nil {
		return nil, fmt.Errorf("read the users fixture: %w", err)
	}
	if len(file.Users) == 0 {
		return nil, fmt.Errorf("the users fixture has no users")
	}
	for position, user := range file.Users {
		if user.ID <= 0 || user.Username == "" {
			return nil, fmt.Errorf("the users fixture: user number %d has no id or username", position+1)
		}
	}
	return file.Users, nil
}

// checkUsersAreLoaded makes sure that the ids of the file mean the same users in the users
// service. Otherwise the demo password would open somebody else's account, or the admin would
// get an id that loading the users later overwrites.
func checkUsersAreLoaded(ctx context.Context, users Users, fixtureUsers []fixtureUser) error {
	for _, expected := range fixtureUsers {
		account, err := users.GetUser(ctx, expected.ID)
		switch {
		case errors.Is(err, domain.ErrUserNotFound):
			return fmt.Errorf("user %d %q is not in the users service, load the users first (`make -C services/users seed`)",
				expected.ID, expected.Username)
		case err != nil:
			return fmt.Errorf("check user %d: %w", expected.ID, err)
		case !strings.EqualFold(account.Username, expected.Username):
			return fmt.Errorf("user %d is %q in the users service and %q in the file, load the users first",
				expected.ID, account.Username, expected.Username)
		}
	}
	return nil
}

// checkAdminNameIsFree refuses to promote an account that signs in as an ordinary user:
// registration is open, so it may belong to anybody.
func checkAdminNameIsFree(ctx context.Context, authRepository repository.Repository, users Users) error {
	account, err := users.GetUserByUsername(ctx, AdminUsername)
	if errors.Is(err, domain.ErrUserNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("look up the admin: %w", err)
	}
	credentials, err := authRepository.GetCredentialsByUserID(ctx, account.UserID)
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return nil
	case err != nil:
		return fmt.Errorf("look up the credentials of the admin: %w", err)
	case credentials.Role != domain.RoleAdmin:
		return fmt.Errorf("the username %q belongs to an account with the role %q (user %d), it is not made an admin",
			AdminUsername, credentials.Role, account.UserID)
	}
	return nil
}

func saveCredentials(ctx context.Context, authRepository repository.Repository, hasher *password.Hasher,
	userID int64, username, secret string, role domain.Role) error {
	passwordHash, err := hasher.Hash(ctx, secret)
	if err != nil {
		return fmt.Errorf("hash the password of %q: %w", username, err)
	}
	err = authRepository.SaveCredentials(ctx, &domain.Credentials{UserID: userID, Username: username, PasswordHash: passwordHash, Role: role})
	if err != nil {
		return fmt.Errorf("save the credentials of %q: %w", username, err)
	}
	return nil
}
