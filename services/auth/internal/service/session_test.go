package service

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"

	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/repository"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/token"
)

// newTestServiceWithSignedInAnna has "anna" registered and recognises her refresh token.
func newTestServiceWithSignedInAnna(t *testing.T) (testService, int64) {
	t.Helper()
	auth := newTestService(t)
	userID := registerAnna(t, auth).UserID
	auth.repository.tokenOwner = userID
	return auth, userID
}

func TestRefresh_ExchangesTheTokenForANewPair(t *testing.T) {
	auth, userID := newTestServiceWithSignedInAnna(t)
	if err := auth.repository.SetRole(context.Background(), userID, domain.RoleAdmin); err != nil {
		t.Fatal(err)
	}

	tokens, err := auth.Refresh(context.Background(), "presented-token")
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}

	if tokens.RefreshToken == "" || tokens.RefreshToken == "presented-token" || tokens.AccessToken == "" {
		t.Errorf("got %+v, want a new pair", tokens)
	}
	if len(auth.repository.rotatedHashes) != 1 || !bytes.Equal(auth.repository.rotatedHashes[0], token.HashRefreshToken("presented-token")) {
		t.Errorf("rotated %x, want the hash of the presented token", auth.repository.rotatedHashes)
	}
}

func TestRefresh_AsksToSignInAgainForATokenThatCannotBeUsed(t *testing.T) {
	tests := map[string]error{
		"unknown": repository.ErrNotFound,
		"expired": repository.ErrTokenExpired,
		"reused":  repository.ErrTokenReused,
	}
	for name, rotateError := range tests {
		t.Run(name, func(t *testing.T) {
			auth, _ := newTestServiceWithSignedInAnna(t)
			auth.repository.rotateError = rotateError

			_, err := auth.Refresh(context.Background(), "presented-token")

			wantCode(t, err, codes.Unauthenticated)
			// only a reuse is a sign of a theft worth a warning
			if warned := strings.Contains(auth.logs.String(), "level=WARN"); warned != (rotateError == repository.ErrTokenReused) {
				t.Errorf("warning logged: %v; logs: %s", warned, auth.logs)
			}
		})
	}
}

func TestRefresh_KeepsTheTokenWhenTheAccountCannotBeChecked(t *testing.T) {
	auth, userID := newTestServiceWithSignedInAnna(t)

	auth.users.unavailable = true
	_, err := auth.Refresh(context.Background(), "presented-token")
	wantCode(t, err, codes.Unavailable)

	auth.users.unavailable = false
	auth.users.accounts[userID] = domain.Account{UserID: userID, Username: "anna", IsActive: false}
	_, err = auth.Refresh(context.Background(), "presented-token")
	wantCode(t, err, codes.PermissionDenied)

	if len(auth.repository.rotatedHashes) != 0 {
		t.Error("the token was used up")
	}
}

func TestLogout_EndsTheSessionOfTheToken(t *testing.T) {
	auth := newTestService(t)

	if err := auth.Logout(context.Background(), "presented-token"); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if len(auth.repository.deletedHashes) != 1 || !bytes.Equal(auth.repository.deletedHashes[0], token.HashRefreshToken("presented-token")) {
		t.Errorf("deleted %x, want the hash of the presented token", auth.repository.deletedHashes)
	}
}

func TestRefreshAndLogout_RequireAToken(t *testing.T) {
	auth := newTestService(t)

	_, err := auth.Refresh(context.Background(), "")
	wantCode(t, err, codes.InvalidArgument)
	wantCode(t, auth.Logout(context.Background(), ""), codes.InvalidArgument)
}

func TestSetRole_ChangesTheRoleOfAnAccount(t *testing.T) {
	auth := newTestService(t)
	userID := registerAnna(t, auth).UserID

	if err := auth.SetRole(context.Background(), userID, domain.RoleAdmin); err != nil {
		t.Fatalf("SetRole: %v", err)
	}
	if auth.repository.credentials[userID].Role != domain.RoleAdmin {
		t.Errorf("role = %q, want admin", auth.repository.credentials[userID].Role)
	}

	wantCode(t, auth.SetRole(context.Background(), 999, domain.RoleUser), codes.NotFound)
	wantCode(t, auth.SetRole(context.Background(), 0, domain.RoleUser), codes.InvalidArgument)
	wantCode(t, auth.SetRole(context.Background(), userID, domain.Role("")), codes.InvalidArgument)
}
