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

func TestService_DeleteUser_RejectsAnInvalidUserReference(t *testing.T) {
	for name, ref := range map[string]domain.UserRef{
		"neither id nor username":          {},
		"negative id":                      {ID: -1},
		"username that is not valid UTF-8": {Username: "ann\xffa"},
	} {
		fake := &fakeRepository{}

		_, err := newTestService(fake).DeleteUser(context.Background(), ref)

		if got := codeOf(err); got != codes.InvalidArgument {
			t.Errorf("%s: code = %v, want InvalidArgument (err=%v)", name, got, err)
		}
		if fake.callCounts["ArchiveUser"] != 0 {
			t.Errorf("%s: the repository was called, want no call for an invalid request", name)
		}
	}
}

func TestService_DeleteUser_ArchivesAndReportsWhetherAnythingChanged(t *testing.T) {
	for _, archivedNow := range []bool{true, false} {
		fake := &fakeRepository{
			archiveUserFunc: func(context.Context, domain.UserRef) (bool, error) { return archivedNow, nil },
		}

		deleted, err := newTestService(fake).DeleteUser(context.Background(), domain.UserRef{Username: " Anna "})
		if err != nil {
			t.Fatalf("DeleteUser (archived now: %v): %v", archivedNow, err)
		}

		// deleting an already archived user is not an error, it just reports false
		if deleted != archivedNow {
			t.Errorf("deleted = %v, want %v as reported by the repository", deleted, archivedNow)
		}
		if fake.receivedRef != (domain.UserRef{Username: " Anna "}) {
			t.Errorf("repository received %+v, want the username exactly as given", fake.receivedRef)
		}
	}
}

func TestService_DeleteUser_RepositoryErrors(t *testing.T) {
	tests := []struct {
		name            string
		repositoryError error
		wantCode        codes.Code
	}{
		{"missing user", fmt.Errorf("user id=9: %w", repository.ErrNotFound), codes.NotFound},
		{"other failure", errors.New("connection refused"), codes.Internal},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			fake := &fakeRepository{
				archiveUserFunc: func(context.Context, domain.UserRef) (bool, error) { return false, testCase.repositoryError },
			}

			_, err := newTestService(fake).DeleteUser(context.Background(), domain.UserRef{ID: 9})

			if got := codeOf(err); got != testCase.wantCode {
				t.Errorf("code = %v, want %v (err=%v)", got, testCase.wantCode, err)
			}
		})
	}
}
