//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/repository"
)

func annaCredentials() *domain.Credentials {
	return &domain.Credentials{UserID: 7, Username: "Anna", PasswordHash: "hash-of-anna", Role: domain.RoleUser}
}

func TestIntegration_CreatedCredentialsAreFoundByUsernameInAnyLetterCase(t *testing.T) {
	ctx := context.Background()
	repo := newEmptyTestRepository(t)

	if err := repo.CreateCredentials(ctx, annaCredentials()); err != nil {
		t.Fatalf("create: %v", err)
	}

	got, err := repo.GetCredentialsByUsername(ctx, "aNNa")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if *got != *annaCredentials() {
		t.Errorf("got %+v, want %+v", *got, *annaCredentials())
	}

	if _, err := repo.GetCredentialsByUsername(ctx, "bob"); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("unknown username: got %v, want ErrNotFound", err)
	}
}

func TestIntegration_CredentialsAreUniquePerUserAndUsername(t *testing.T) {
	ctx := context.Background()
	repo := newEmptyTestRepository(t)
	if err := repo.CreateCredentials(ctx, annaCredentials()); err != nil {
		t.Fatalf("create: %v", err)
	}

	sameUser := &domain.Credentials{UserID: 7, Username: "other", PasswordHash: "x", Role: domain.RoleUser}
	sameUsername := &domain.Credentials{UserID: 8, Username: "ANNA", PasswordHash: "x", Role: domain.RoleUser}
	for name, duplicate := range map[string]*domain.Credentials{"same user": sameUser, "same username": sameUsername} {
		if err := repo.CreateCredentials(ctx, duplicate); !errors.Is(err, repository.ErrAlreadyExists) {
			t.Errorf("%s: got %v, want ErrAlreadyExists", name, err)
		}
	}
}

func TestIntegration_SavedCredentialsReplaceTheStoredOnes(t *testing.T) {
	ctx := context.Background()
	repo := newEmptyTestRepository(t)

	if err := repo.SaveCredentials(ctx, annaCredentials()); err != nil {
		t.Fatalf("first save: %v", err)
	}
	changed := &domain.Credentials{UserID: 7, Username: "Anna", PasswordHash: "new-hash", Role: domain.RoleAdmin}
	if err := repo.SaveCredentials(ctx, changed); err != nil {
		t.Fatalf("second save: %v", err)
	}

	got, err := repo.GetCredentialsByUserID(ctx, 7)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if *got != *changed {
		t.Errorf("got %+v, want %+v", *got, *changed)
	}

	takenUsername := &domain.Credentials{UserID: 8, Username: "anna", PasswordHash: "x", Role: domain.RoleUser}
	if err := repo.SaveCredentials(ctx, takenUsername); !errors.Is(err, repository.ErrAlreadyExists) {
		t.Errorf("username of another user: got %v, want ErrAlreadyExists", err)
	}
}

func TestIntegration_SetRoleChangesTheRole(t *testing.T) {
	ctx := context.Background()
	repo := newEmptyTestRepository(t)
	if err := repo.CreateCredentials(ctx, annaCredentials()); err != nil {
		t.Fatalf("create: %v", err)
	}

	if err := repo.SetRole(ctx, 7, domain.RoleAdmin); err != nil {
		t.Fatalf("set role: %v", err)
	}

	got, err := repo.GetCredentialsByUserID(ctx, 7)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Role != domain.RoleAdmin {
		t.Errorf("role = %q, want admin", got.Role)
	}

	if err := repo.SetRole(ctx, 99, domain.RoleAdmin); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("unknown user: got %v, want ErrNotFound", err)
	}
	if _, err := repo.GetCredentialsByUserID(ctx, 99); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("get unknown user: got %v, want ErrNotFound", err)
	}
}
