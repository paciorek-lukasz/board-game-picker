package service

import (
	"context"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/domain"
)

// registerAnna creates the account "anna" with the password "long enough".
func registerAnna(t *testing.T, auth testService) *domain.SignedIn {
	t.Helper()
	signedIn, err := auth.Register(context.Background(), "anna", "long enough", "")
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	return signedIn
}

func TestLogin_StartsAnotherSession(t *testing.T) {
	auth := newTestService(t)
	registered := registerAnna(t, auth)

	signedIn, err := auth.Login(context.Background(), "ANNA", "long enough")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if signedIn.UserID != registered.UserID || signedIn.Tokens.RefreshToken == registered.Tokens.RefreshToken {
		t.Errorf("got %+v, want the same user with a new refresh token", signedIn)
	}
	if len(auth.repository.createdSessions) != 2 {
		t.Errorf("%d sessions, want 2", len(auth.repository.createdSessions))
	}
}

func TestLogin_AnswersTheSameForAnUnknownNameAndAWrongPassword(t *testing.T) {
	auth := newTestService(t)
	registerAnna(t, auth)

	_, unknownNameError := auth.Login(context.Background(), "bob", "long enough")
	_, wrongPasswordError := auth.Login(context.Background(), "anna", "wrong password")

	wantCode(t, unknownNameError, codes.Unauthenticated)
	wantCode(t, wrongPasswordError, codes.Unauthenticated)
	if status.Convert(unknownNameError).Message() != status.Convert(wrongPasswordError).Message() {
		t.Errorf("messages differ: %q and %q", unknownNameError, wrongPasswordError)
	}
}

func TestLogin_RefusesInputThatCannotBelongToAnAccount(t *testing.T) {
	auth := newTestService(t)
	tests := map[string]struct{ username, password string }{
		"empty username":      {"", "long enough"},
		"empty password":      {"anna", ""},
		"129 characters":      {"anna", strings.Repeat("a", 129)},
		"NUL in the username": {"an\x00na", "long enough"},
	}
	for name, testCase := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := auth.Login(context.Background(), testCase.username, testCase.password)
			wantCode(t, err, codes.InvalidArgument)
		})
	}
}

// An archived account is told so only after the right password, so that nobody else learns
// that the account exists.
func TestLogin_RefusesAnArchivedAccount(t *testing.T) {
	auth := newTestService(t)
	userID := registerAnna(t, auth).UserID
	auth.users.accounts[userID] = domain.Account{UserID: userID, Username: "anna", IsActive: false}

	_, err := auth.Login(context.Background(), "anna", "long enough")
	wantCode(t, err, codes.PermissionDenied)

	_, err = auth.Login(context.Background(), "anna", "wrong password")
	wantCode(t, err, codes.Unauthenticated)

	if len(auth.repository.createdSessions) != 1 { // the one of Register
		t.Errorf("%d sessions, want 1", len(auth.repository.createdSessions))
	}
}

func TestLogin_IsUnavailableWithoutTheUsersService(t *testing.T) {
	auth := newTestService(t)
	registerAnna(t, auth)
	auth.users.unavailable = true

	_, err := auth.Login(context.Background(), "anna", "long enough")

	wantCode(t, err, codes.Unavailable)
}
