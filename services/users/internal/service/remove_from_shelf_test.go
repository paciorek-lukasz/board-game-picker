package service

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"google.golang.org/grpc/codes"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/repository"
)

func TestService_RemoveFromShelf_RejectsInvalidRequests(t *testing.T) {
	tests := []struct {
		name   string
		ref    domain.UserRef
		gameID int64
	}{
		{"no user given", domain.UserRef{}, 100},
		{"username that is not valid UTF-8", domain.UserRef{Username: "ann\xffa"}, 100},
		{"game id zero", domain.UserRef{ID: 1}, 0},
		{"negative game id", domain.UserRef{ID: 1}, -4},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			fake := &fakeRepository{}

			_, err := newTestService(fake).RemoveFromShelf(context.Background(), testCase.ref, testCase.gameID)

			if got := codeOf(err); got != codes.InvalidArgument {
				t.Errorf("code = %v, want InvalidArgument (err=%v)", got, err)
			}
			if fake.callCounts["RemoveFromShelf"] != 0 {
				t.Errorf("the repository was called, want no call for an invalid request")
			}
		})
	}
}

func TestService_RemoveFromShelf_ReportsWhetherTheGameWasOnTheShelf(t *testing.T) {
	for _, wasOnShelf := range []bool{true, false} {
		fake := &fakeRepository{
			removeFromShelfFunc: func(context.Context, domain.UserRef, int64) (bool, error) { return wasOnShelf, nil },
		}

		removed, err := newTestService(fake).RemoveFromShelf(context.Background(), domain.UserRef{Username: " Anna "}, 100)
		if err != nil {
			t.Fatalf("RemoveFromShelf (was on the shelf: %v): %v", wasOnShelf, err)
		}

		// removing a game that is not on the shelf is not an error, it just reports false
		if removed != wasOnShelf {
			t.Errorf("removed = %v, want %v as reported by the repository", removed, wasOnShelf)
		}
		if fake.receivedRef != (domain.UserRef{Username: " Anna "}) || fake.receivedGameID != 100 {
			t.Errorf("repository received user %+v and game %d, want the username exactly as given and 100", fake.receivedRef, fake.receivedGameID)
		}
	}
}

func TestService_RemoveFromShelf_RepositoryErrors(t *testing.T) {
	tests := []struct {
		name            string
		repositoryError error
		wantCode        codes.Code
	}{
		{"missing user", fmt.Errorf("user id=9: %w", repository.ErrNotFound), codes.NotFound},
		{"archived user", fmt.Errorf("user id=9: %w", repository.ErrUserArchived), codes.FailedPrecondition},
		{"other failure", errors.New("connection refused"), codes.Internal},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			fake := &fakeRepository{
				removeFromShelfFunc: func(context.Context, domain.UserRef, int64) (bool, error) { return false, testCase.repositoryError },
			}

			_, err := newTestService(fake).RemoveFromShelf(context.Background(), domain.UserRef{ID: 9}, 1)

			if got := codeOf(err); got != testCase.wantCode {
				t.Errorf("code = %v, want %v (err=%v)", got, testCase.wantCode, err)
			}
		})
	}
}
