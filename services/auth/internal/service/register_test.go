package service

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"

	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/token"
)

func TestRegister_CreatesTheAccountAndSignsTheUserIn(t *testing.T) {
	auth := newTestService(t)

	signedIn, err := auth.Register(context.Background(), "anna", "long enough", "Anna")
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	stored := auth.repository.credentials[signedIn.UserID]
	if stored.Username != "anna" || stored.Role != domain.RoleUser || strings.Contains(stored.PasswordHash, "long enough") {
		t.Errorf("stored credentials %+v, want anna as a user with a hashed password", stored)
	}
	if len(auth.repository.createdSessions) != 1 {
		t.Fatalf("%d sessions created, want 1", len(auth.repository.createdSessions))
	}
	session := auth.repository.createdSessions[0]
	if session.UserID != signedIn.UserID || !bytes.Equal(session.Token.Hash, token.HashRefreshToken(signedIn.Tokens.RefreshToken)) {
		t.Errorf("session %+v does not belong to the returned refresh token", session)
	}
	// ADR 0003: a refresh token lives 7 days, a session 30
	if !session.Token.ExpiresAt.Equal(testTime.Add(7*24*time.Hour)) || !session.SessionExpiresAt.Equal(testTime.Add(30*24*time.Hour)) {
		t.Errorf("token until %v, session until %v", session.Token.ExpiresAt, session.SessionExpiresAt)
	}
	if signedIn.Tokens.AccessToken == "" || !signedIn.Tokens.AccessTokenExpiresAt.Equal(testTime.Add(15*time.Minute)) {
		t.Errorf("access token %q until %v", signedIn.Tokens.AccessToken, signedIn.Tokens.AccessTokenExpiresAt)
	}
}

func TestRegister_RefusesAPasswordOfAWrongLengthBeforeCreatingTheUser(t *testing.T) {
	tests := map[string]struct {
		password string
		wantCode codes.Code
	}{
		"7 characters":   {"1234567", codes.InvalidArgument},
		"8 characters":   {"12345678", codes.OK},
		"8 polish":       {"żółćżółć", codes.OK}, // characters are counted, not bytes
		"128 characters": {strings.Repeat("a", 128), codes.OK},
		"129 characters": {strings.Repeat("a", 129), codes.InvalidArgument},
	}
	for name, testCase := range tests {
		t.Run(name, func(t *testing.T) {
			auth := newTestService(t)

			_, err := auth.Register(context.Background(), "anna", testCase.password, "")

			wantCode(t, err, testCase.wantCode)
			if testCase.wantCode != codes.OK && auth.users.addedCount != 0 {
				t.Error("a user was created for a refused password")
			}
		})
	}
}

func TestRegister_CompletesAnAccountLeftWithoutCredentials(t *testing.T) {
	auth := newTestService(t)
	auth.users.accounts[5] = domain.Account{UserID: 5, Username: "Anna", IsActive: true}

	signedIn, err := auth.Register(context.Background(), "anna", "long enough", "")
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if signedIn.UserID != 5 || auth.repository.credentials[5].Username != "Anna" {
		t.Errorf("user %d with credentials %+v, want user 5 with the username of the users service", signedIn.UserID, auth.repository.credentials[5])
	}

	_, err = auth.Register(context.Background(), "ANNA", "another password", "")
	wantCode(t, err, codes.AlreadyExists)
}

func TestRegister_DoesNotCompleteAnArchivedAccount(t *testing.T) {
	auth := newTestService(t)
	auth.users.accounts[5] = domain.Account{UserID: 5, Username: "anna", IsActive: false}

	_, err := auth.Register(context.Background(), "anna", "long enough", "")

	wantCode(t, err, codes.AlreadyExists)
	if len(auth.repository.credentials) != 0 {
		t.Error("an archived account got credentials")
	}
}

func TestRegister_PassesOnWhatTheUsersServiceRefuses(t *testing.T) {
	auth := newTestService(t)
	auth.users.addError = &domain.InvalidInputError{Message: "username must not contain whitespace"}

	_, err := auth.Register(context.Background(), "an na", "long enough", "")

	wantCode(t, err, codes.InvalidArgument)
	if !strings.Contains(err.Error(), "username must not contain whitespace") {
		t.Errorf("error %q does not say what is wrong", err)
	}

	auth.users.addError, auth.users.unavailable = nil, true
	_, err = auth.Register(context.Background(), "anna", "long enough", "")
	wantCode(t, err, codes.Unavailable)
}
