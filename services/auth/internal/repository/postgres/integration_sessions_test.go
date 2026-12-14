//go:build integration

package postgres

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/repository"
)

const (
	day  = 24 * time.Hour
	week = 7 * day
)

var loginTime = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

// newRepositoryWithAnna returns a repository holding the credentials of user 7.
func newRepositoryWithAnna(t *testing.T) *postgresRepository {
	t.Helper()
	repo := newEmptyTestRepository(t)
	if err := repo.CreateCredentials(context.Background(), annaCredentials()); err != nil {
		t.Fatalf("create credentials: %v", err)
	}
	return repo
}

// startSession signs user 7 in at loginTime with the given first refresh token.
func startSession(t *testing.T, repo *postgresRepository, tokenHash string) {
	t.Helper()
	err := repo.CreateSession(context.Background(), &domain.NewSession{
		UserID:           7,
		SessionExpiresAt: loginTime.Add(30 * day),
		Token:            domain.NewRefreshToken{Hash: []byte(tokenHash), ExpiresAt: loginTime.Add(week)},
	})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
}

func TestIntegration_RefreshTokenOfANewSessionIsFound(t *testing.T) {
	ctx := context.Background()
	repo := newRepositoryWithAnna(t)
	startSession(t, repo, "first")

	userID, err := repo.FindRefreshToken(ctx, []byte("first"))
	if err != nil || userID != 7 {
		t.Errorf("got user %d, %v; want user 7", userID, err)
	}
	if _, err := repo.FindRefreshToken(ctx, []byte("unknown")); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("unknown token: got %v, want ErrNotFound", err)
	}
}

// rotate exchanges one refresh token for another, valid for a week from the moment of the call.
func rotate(repo *postgresRepository, usedHash, nextHash string, at time.Time) error {
	return repo.RotateRefreshToken(context.Background(), []byte(usedHash),
		&domain.NewRefreshToken{Hash: []byte(nextHash), ExpiresAt: at.Add(week)}, at)
}

func TestIntegration_RotatedTokenIsReplacedByTheNextOne(t *testing.T) {
	repo := newRepositoryWithAnna(t)
	startSession(t, repo, "first")

	if err := rotate(repo, "first", "second", loginTime.Add(day)); err != nil {
		t.Fatalf("first rotation: %v", err)
	}
	if err := rotate(repo, "second", "third", loginTime.Add(2*day)); err != nil {
		t.Fatalf("second rotation: %v", err)
	}
	if err := rotate(repo, "unknown", "fourth", loginTime.Add(2*day)); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("unknown token: got %v, want ErrNotFound", err)
	}
}

func TestIntegration_ReusingATokenEndsItsSessionOnly(t *testing.T) {
	ctx := context.Background()
	repo := newRepositoryWithAnna(t)
	startSession(t, repo, "stolen")
	startSession(t, repo, "other-session")
	if err := rotate(repo, "stolen", "held-by-thief", loginTime.Add(day)); err != nil {
		t.Fatalf("rotate: %v", err)
	}

	// long after the used token itself has expired: the reuse is still recognised
	err := rotate(repo, "stolen", "never-stored", loginTime.Add(10*day))
	if !errors.Is(err, repository.ErrTokenReused) {
		t.Fatalf("second use: got %v, want ErrTokenReused", err)
	}

	for _, endedHash := range []string{"stolen", "held-by-thief", "never-stored"} {
		if _, err := repo.FindRefreshToken(ctx, []byte(endedHash)); !errors.Is(err, repository.ErrNotFound) {
			t.Errorf("token %q: got %v, want ErrNotFound", endedHash, err)
		}
	}
	if _, err := repo.FindRefreshToken(ctx, []byte("other-session")); err != nil {
		t.Errorf("the other session is gone: %v", err)
	}
}

func TestIntegration_ExpiredTokenIsRefused(t *testing.T) {
	repo := newRepositoryWithAnna(t)
	startSession(t, repo, "first")

	if err := rotate(repo, "first", "second", loginTime.Add(week)); !errors.Is(err, repository.ErrTokenExpired) {
		t.Errorf("got %v, want ErrTokenExpired", err)
	}
}

func TestIntegration_RefreshingDoesNotMoveTheEndOfTheSession(t *testing.T) {
	repo := newRepositoryWithAnna(t)
	startSession(t, repo, "day0")

	// refreshed every 6 days, so no single token ever gets old
	previousHash := "day0"
	for _, refreshDay := range []int{6, 12, 18, 24} {
		nextHash := previousHash + "+"
		if err := rotate(repo, previousHash, nextHash, loginTime.Add(time.Duration(refreshDay)*day)); err != nil {
			t.Fatalf("day %d: %v", refreshDay, err)
		}
		previousHash = nextHash
	}

	if err := rotate(repo, previousHash, "too-late", loginTime.Add(30*day)); !errors.Is(err, repository.ErrTokenExpired) {
		t.Errorf("day 30: got %v, want ErrTokenExpired", err)
	}
}

func TestIntegration_OnlyOneOfParallelRotationsOfATokenSucceeds(t *testing.T) {
	ctx := context.Background()
	repo := newRepositoryWithAnna(t)
	startSession(t, repo, "shared")

	const callers = 8
	outcomes := make(chan error, callers)
	for caller := range callers {
		go func() { outcomes <- rotate(repo, "shared", fmt.Sprintf("next-%d", caller), loginTime.Add(day)) }()
	}

	succeeded := 0
	for range callers {
		err := <-outcomes
		switch {
		case err == nil:
			succeeded++
		case !errors.Is(err, repository.ErrTokenReused) && !errors.Is(err, repository.ErrNotFound):
			t.Errorf("unexpected error: %v", err)
		}
	}
	if succeeded != 1 {
		t.Errorf("%d rotations succeeded, want 1", succeeded)
	}
	// the others reused the token, so the session and the winner's new token are gone
	for caller := range callers {
		if _, err := repo.FindRefreshToken(ctx, []byte(fmt.Sprintf("next-%d", caller))); !errors.Is(err, repository.ErrNotFound) {
			t.Errorf("token of caller %d: got %v, want ErrNotFound", caller, err)
		}
	}
}

func TestIntegration_DeletingASessionByAnyOfItsTokensLeavesTheOthers(t *testing.T) {
	ctx := context.Background()
	repo := newRepositoryWithAnna(t)
	startSession(t, repo, "first")
	startSession(t, repo, "other-session")
	if err := rotate(repo, "first", "second", loginTime.Add(day)); err != nil {
		t.Fatalf("rotate: %v", err)
	}

	for attempt := range 2 { // repeating is not an error
		if err := repo.DeleteSession(ctx, []byte("first")); err != nil {
			t.Fatalf("delete, attempt %d: %v", attempt+1, err)
		}
	}

	if _, err := repo.FindRefreshToken(ctx, []byte("second")); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("token of the deleted session: got %v, want ErrNotFound", err)
	}
	if _, err := repo.FindRefreshToken(ctx, []byte("other-session")); err != nil {
		t.Errorf("the other session is gone: %v", err)
	}
}

func TestIntegration_OnlySessionsWithoutAUsableTokenAreCleanedUp(t *testing.T) {
	ctx := context.Background()
	repo := newRepositoryWithAnna(t)
	startSession(t, repo, "abandoned") // never refreshed: dead after a week
	startSession(t, repo, "in-use")
	if err := rotate(repo, "in-use", "current", loginTime.Add(6*day)); err != nil {
		t.Fatalf("rotate: %v", err)
	}

	deleted, err := repo.DeleteDeadSessions(ctx, loginTime.Add(8*day))
	if err != nil || deleted != 1 {
		t.Fatalf("deleted %d, %v; want 1", deleted, err)
	}

	if _, err := repo.FindRefreshToken(ctx, []byte("abandoned")); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("abandoned session: got %v, want ErrNotFound", err)
	}
	// the used token of a living session is kept although it expired: its reuse shows a theft
	if err := rotate(repo, "in-use", "x", loginTime.Add(8*day)); !errors.Is(err, repository.ErrTokenReused) {
		t.Errorf("used token after the cleanup: got %v, want ErrTokenReused", err)
	}
}
