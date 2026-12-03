package service

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/repository"
)

func TestService_GetUser_RejectsAnInvalidUserReference(t *testing.T) {
	tests := []struct {
		name    string
		request *domain.GetUserRequest
	}{
		{"nil request", nil},
		{"neither id nor username", &domain.GetUserRequest{}},
		{"username longer than 100 characters", &domain.GetUserRequest{Ref: domain.UserRef{Username: strings.Repeat("a", 101)}}},
		{"username that is not valid UTF-8", &domain.GetUserRequest{Ref: domain.UserRef{Username: "ann\xffa"}}},
		{"username with a NUL byte", &domain.GetUserRequest{Ref: domain.UserRef{Username: "ann\x00a"}}},
		{"negative id", &domain.GetUserRequest{Ref: domain.UserRef{ID: -5}}},
		{"negative shelf limit with the shelf requested", &domain.GetUserRequest{Ref: domain.UserRef{ID: 1}, IncludeShelf: true, ShelfLimit: -1}},
		{"negative shelf offset with the shelf requested", &domain.GetUserRequest{Ref: domain.UserRef{ID: 1}, IncludeShelf: true, ShelfOffset: -1}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			fake := &fakeRepository{}

			_, err := newTestService(fake).GetUser(context.Background(), testCase.request)

			if got := codeOf(err); got != codes.InvalidArgument {
				t.Errorf("code = %v, want InvalidArgument (err=%v)", got, err)
			}
			if len(fake.callCounts) != 0 {
				t.Errorf("the repository was called (%v), want no calls for an invalid request", fake.callCounts)
			}
		})
	}
}

func TestService_GetUser_WithoutTheShelfDoesNotTouchIt(t *testing.T) {
	foundUser := &domain.User{ID: 3, Username: "Anna"}
	fake := &fakeRepository{
		getUserFunc: func(context.Context, domain.UserRef) (*domain.User, error) { return foundUser, nil },
	}

	// the shelf paging fields are ignored when the shelf is not requested, even if negative
	response, err := newTestService(fake).GetUser(context.Background(), &domain.GetUserRequest{
		Ref: domain.UserRef{Username: "Anna"}, ShelfLimit: -1,
	})
	if err != nil {
		t.Fatalf("GetUser: %v", err)
	}

	if response.User != foundUser || response.Shelf != nil || response.ShelfTotal != 0 {
		t.Errorf("response = %+v, want only the user", response)
	}
	if fake.receivedRef != (domain.UserRef{Username: "Anna"}) {
		t.Errorf("repository received %+v, want the username Anna", fake.receivedRef)
	}
	if fake.callCounts["GetUser"] != 1 || fake.callCounts["GetUserWithShelf"] != 0 || fake.callCounts["GetShelf"] != 0 {
		t.Errorf("repository calls = %v, want exactly one GetUser", fake.callCounts)
	}
}

func TestService_GetUser_WithTheShelfReadsItInOneSnapshot(t *testing.T) {
	foundUser := &domain.User{ID: 3, Username: "Anna"}
	shelfPage := []*domain.ShelfItem{{GameID: 11}, {GameID: 12}}
	fake := &fakeRepository{
		getUserWithShelfFunc: func(context.Context, domain.UserRef, *repository.ShelfFilters) (*domain.User, []*domain.ShelfItem, int64, error) {
			return foundUser, shelfPage, 40, nil
		},
	}

	response, err := newTestService(fake).GetUser(context.Background(), &domain.GetUserRequest{
		Ref: domain.UserRef{ID: 3}, IncludeShelf: true, ShelfLimit: 2, ShelfOffset: 10,
	})
	if err != nil {
		t.Fatalf("GetUser: %v", err)
	}

	if response.User != foundUser || !reflect.DeepEqual(response.Shelf, shelfPage) || response.ShelfTotal != 40 {
		t.Errorf("response = %+v, want the user, the shelf page and the shelf total 40", response)
	}
	wantFilters := &repository.ShelfFilters{Limit: 2, Offset: 10}
	if !reflect.DeepEqual(fake.receivedShelfFilters, wantFilters) {
		t.Errorf("repository received shelf filters %+v, want %+v", fake.receivedShelfFilters, wantFilters)
	}
	if fake.callCounts["GetUserWithShelf"] != 1 || fake.callCounts["GetUser"] != 0 || fake.callCounts["GetShelf"] != 0 {
		t.Errorf("repository calls = %v, want exactly one GetUserWithShelf (one snapshot)", fake.callCounts)
	}
}

func TestService_GetUser_RepositoryErrors(t *testing.T) {
	tests := []struct {
		name            string
		includeShelf    bool
		repositoryError error
		wantCode        codes.Code
	}{
		{"missing user", false, fmt.Errorf("user id=9: %w", repository.ErrNotFound), codes.NotFound},
		{"missing user with the shelf", true, fmt.Errorf("user id=9: %w", repository.ErrNotFound), codes.NotFound},
		{"timeout", false, fmt.Errorf("query: %w", context.DeadlineExceeded), codes.DeadlineExceeded},
		{"other failure", true, errors.New("connection refused"), codes.Internal},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			fake := &fakeRepository{
				getUserFunc: func(context.Context, domain.UserRef) (*domain.User, error) { return nil, testCase.repositoryError },
				getUserWithShelfFunc: func(context.Context, domain.UserRef, *repository.ShelfFilters) (*domain.User, []*domain.ShelfItem, int64, error) {
					return nil, nil, 0, testCase.repositoryError
				},
			}

			_, err := newTestService(fake).GetUser(context.Background(),
				&domain.GetUserRequest{Ref: domain.UserRef{ID: 9}, IncludeShelf: testCase.includeShelf})

			if got := codeOf(err); got != testCase.wantCode {
				t.Errorf("code = %v, want %v (err=%v)", got, testCase.wantCode, err)
			}
		})
	}
}

// A username is looked up exactly as given: the registration rules may change over time, and
// an account created under older rules must stay findable. A name that cannot exist is simply
// not found, and nothing is trimmed on the way.
func TestService_GetUser_LooksTheUsernameUpExactlyAsGiven(t *testing.T) {
	for _, username := range []string{" Anna", "Anna ", "  ", "ab", "anna kowalska", "Łukasz", strings.Repeat("a", 100)} {
		fake := &fakeRepository{
			getUserFunc: func(context.Context, domain.UserRef) (*domain.User, error) {
				return nil, fmt.Errorf("user: %w", repository.ErrNotFound)
			},
		}

		_, err := newTestService(fake).GetUser(context.Background(), &domain.GetUserRequest{Ref: domain.UserRef{Username: username}})

		if got := codeOf(err); got != codes.NotFound {
			t.Errorf("username %q: code = %v, want NotFound (err=%v)", username, got, err)
		}
		if fake.receivedRef != (domain.UserRef{Username: username}) {
			t.Errorf("username %q: repository received %+v, want the value unchanged", username, fake.receivedRef)
		}
	}
}
