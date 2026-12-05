//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/repository"
)

func TestIntegration_AddAndGetUser(t *testing.T) {
	ctx := context.Background()
	repo := NewPostgresRepository(newTestPoolWithEmptyUsersTable(t))

	added, err := repo.AddUser(ctx, &domain.NewUser{
		Username: "Anna", DisplayName: "Anna K.", Bio: "Loves co-ops", Country: "Poland",
	})
	if err != nil {
		t.Fatalf("AddUser: %v", err)
	}

	if added.ID <= 0 {
		t.Errorf("ID = %d, want a generated positive id", added.ID)
	}
	if !added.IsActive {
		t.Error("a new user must be active")
	}
	if sinceJoined := time.Since(added.JoinedAt); sinceJoined < -clockSkewTolerance || sinceJoined > time.Minute {
		t.Errorf("JoinedAt = %v, want the time of creation set by the database", added.JoinedAt)
	}
	if added.Username != "Anna" || added.DisplayName != "Anna K." || added.Bio != "Loves co-ops" || added.Country != "Poland" {
		t.Errorf("added user = %+v, fields were not stored as given", added)
	}

	byID, err := repo.GetUser(ctx, domain.UserRef{ID: added.ID})
	if err != nil {
		t.Fatalf("GetUser by id: %v", err)
	}
	if byID.Username != "Anna" || byID.Country != "Poland" || !byID.JoinedAt.Equal(added.JoinedAt) {
		t.Errorf("GetUser by id = %+v, want the added user %+v", byID, added)
	}

	// the lookup by username ignores letter case, the stored username keeps its spelling
	byName, err := repo.GetUser(ctx, domain.UserRef{Username: "aNNa"})
	if err != nil {
		t.Fatalf("GetUser by username: %v", err)
	}
	if byName.ID != added.ID || byName.Username != "Anna" {
		t.Errorf("GetUser by username = %+v, want user %d named Anna", byName, added.ID)
	}
}

func TestIntegration_UsernamesAreUniqueIgnoringCase(t *testing.T) {
	ctx := context.Background()
	repo := NewPostgresRepository(newTestPoolWithEmptyUsersTable(t))

	if _, err := repo.AddUser(ctx, &domain.NewUser{Username: "Anna"}); err != nil {
		t.Fatalf("AddUser: %v", err)
	}

	for _, name := range []string{"Anna", "anna", "ANNA"} {
		_, err := repo.AddUser(ctx, &domain.NewUser{Username: name})
		if !errors.Is(err, repository.ErrAlreadyExists) {
			t.Errorf("AddUser(%q) error = %v, want ErrAlreadyExists", name, err)
		}
	}

	// the failed attempts left the original user untouched
	got, err := repo.GetUser(ctx, domain.UserRef{Username: "anna"})
	if err != nil || got.Username != "Anna" {
		t.Errorf("GetUser = %+v, %v; want the original user Anna", got, err)
	}
}

func TestIntegration_MissingUser(t *testing.T) {
	ctx := context.Background()
	repo := NewPostgresRepository(newTestPoolWithEmptyUsersTable(t))

	for name, ref := range map[string]domain.UserRef{
		"by id":       {ID: 42},
		"by username": {Username: "nobody"},
	} {
		if _, err := repo.GetUser(ctx, ref); !errors.Is(err, repository.ErrNotFound) {
			t.Errorf("GetUser %s: error = %v, want ErrNotFound", name, err)
		}
	}
}

func TestIntegration_UpdateUser_ChangesOnlyGivenFields(t *testing.T) {
	ctx := context.Background()
	repo := NewPostgresRepository(newTestPoolWithEmptyUsersTable(t))

	added, err := repo.AddUser(ctx, &domain.NewUser{
		Username: "Anna", DisplayName: "Anna K.", Bio: "Loves co-ops", Country: "Poland",
	})
	if err != nil {
		t.Fatalf("AddUser: %v", err)
	}

	// only the display name is set: everything else must stay as it was
	got, err := repo.UpdateUser(ctx, domain.UserRef{ID: added.ID}, &domain.UserUpdate{DisplayName: stringPtr("Anna Kowalska")})
	if err != nil {
		t.Fatalf("UpdateUser: %v", err)
	}
	if got.DisplayName != "Anna Kowalska" || got.Bio != "Loves co-ops" || got.Country != "Poland" || got.Username != "Anna" {
		t.Errorf("after updating the display name: %+v", got)
	}

	// an empty string is a value: it clears the field (the user is addressed by username here)
	got, err = repo.UpdateUser(ctx, domain.UserRef{Username: "ANNA"}, &domain.UserUpdate{Bio: stringPtr(""), Country: stringPtr("Italy")})
	if err != nil {
		t.Fatalf("UpdateUser by username: %v", err)
	}
	if got.Bio != "" || got.Country != "Italy" || got.DisplayName != "Anna Kowalska" {
		t.Errorf("after clearing the bio and changing the country: %+v", got)
	}

	// the change is stored, not only returned
	stored, err := repo.GetUser(ctx, domain.UserRef{ID: added.ID})
	if err != nil {
		t.Fatalf("GetUser: %v", err)
	}
	if stored.Bio != "" || stored.Country != "Italy" || stored.DisplayName != "Anna Kowalska" || !stored.JoinedAt.Equal(added.JoinedAt) {
		t.Errorf("stored user = %+v", stored)
	}
}

func TestIntegration_UpdateUser_ArchiveAndRestore(t *testing.T) {
	ctx := context.Background()
	repo := NewPostgresRepository(newTestPoolWithEmptyUsersTable(t))

	added, err := repo.AddUser(ctx, &domain.NewUser{Username: "Anna", Bio: "Loves co-ops"})
	if err != nil {
		t.Fatalf("AddUser: %v", err)
	}
	ref := domain.UserRef{ID: added.ID}

	archived, err := repo.UpdateUser(ctx, ref, &domain.UserUpdate{IsActive: boolPtr(false)})
	if err != nil {
		t.Fatalf("archive: %v", err)
	}
	if archived.IsActive || archived.Bio != "Loves co-ops" {
		t.Errorf("archived user = %+v, want inactive with the profile intact", archived)
	}

	// an archived user can still be read
	stored, err := repo.GetUser(ctx, ref)
	if err != nil || stored.IsActive {
		t.Errorf("GetUser of an archived user = %+v, %v; want it returned with is_active=false", stored, err)
	}

	restored, err := repo.UpdateUser(ctx, ref, &domain.UserUpdate{IsActive: boolPtr(true)})
	if err != nil || !restored.IsActive {
		t.Errorf("restore = %+v, %v; want an active user", restored, err)
	}
}

func TestIntegration_UpdateUser_MissingUser(t *testing.T) {
	ctx := context.Background()
	repo := NewPostgresRepository(newTestPoolWithEmptyUsersTable(t))

	newBio := "x"
	for name, ref := range map[string]domain.UserRef{
		"by id":       {ID: 42},
		"by username": {Username: "nobody"},
	} {
		if _, err := repo.UpdateUser(ctx, ref, &domain.UserUpdate{Bio: &newBio}); !errors.Is(err, repository.ErrNotFound) {
			t.Errorf("UpdateUser %s: error = %v, want ErrNotFound", name, err)
		}
	}
}

func TestIntegration_ArchiveUser(t *testing.T) {
	ctx := context.Background()
	repo := NewPostgresRepository(newTestPoolWithEmptyUsersTable(t))

	added, err := repo.AddUser(ctx, &domain.NewUser{Username: "Anna", Country: "Poland"})
	if err != nil {
		t.Fatalf("AddUser: %v", err)
	}

	archived, err := repo.ArchiveUser(ctx, domain.UserRef{Username: "anna"})
	if err != nil || !archived {
		t.Fatalf("first ArchiveUser = %v, %v; want true", archived, err)
	}

	// idempotent: archiving again is not an error, it just reports that nothing changed
	archived, err = repo.ArchiveUser(ctx, domain.UserRef{ID: added.ID})
	if err != nil || archived {
		t.Fatalf("second ArchiveUser = %v, %v; want false and no error", archived, err)
	}

	// the user is kept, only marked as archived
	stored, err := repo.GetUser(ctx, domain.UserRef{ID: added.ID})
	if err != nil {
		t.Fatalf("GetUser: %v", err)
	}
	if stored.IsActive || stored.Country != "Poland" {
		t.Errorf("stored user = %+v, want inactive with the profile intact", stored)
	}

	for name, ref := range map[string]domain.UserRef{"by id": {ID: 42}, "by username": {Username: "nobody"}} {
		if _, err := repo.ArchiveUser(ctx, ref); !errors.Is(err, repository.ErrNotFound) {
			t.Errorf("ArchiveUser %s of a missing user: error = %v, want ErrNotFound", name, err)
		}
	}
}
