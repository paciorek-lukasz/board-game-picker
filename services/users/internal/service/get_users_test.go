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

func TestService_GetUsers_RejectsInvalidRequests(t *testing.T) {
	tests := []struct {
		name    string
		request *domain.GetUsersRequest
	}{
		{"nil request", nil},
		{"negative limit", &domain.GetUsersRequest{Limit: -1}},
		{"negative offset", &domain.GetUsersRequest{Offset: -1}},
		{"username fragment longer than any username", &domain.GetUsersRequest{UsernameContains: strings.Repeat("a", 33)}},
		{"username fragment that is not valid UTF-8", &domain.GetUsersRequest{UsernameContains: "a\xffb"}},
		{"username fragment with a NUL byte", &domain.GetUsersRequest{UsernameContains: "a\x00b"}},
		{"too many countries", &domain.GetUsersRequest{Countries: make([]string, 21)}},
		{"country longer than 100 characters", &domain.GetUsersRequest{Countries: []string{strings.Repeat("a", 101)}}},
		{"country that is not valid UTF-8", &domain.GetUsersRequest{Countries: []string{"Pol\xffand"}}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			fake := &fakeRepository{}

			_, err := newTestService(fake).GetUsers(context.Background(), testCase.request)

			if got := codeOf(err); got != codes.InvalidArgument {
				t.Errorf("code = %v, want InvalidArgument (err=%v)", got, err)
			}
			if fake.callCounts["GetUsers"] != 0 {
				t.Errorf("the repository was called, want no call for an invalid request")
			}
		})
	}
}

func TestService_GetUsers_PassesTheFiltersExactlyAsGivenAndReturnsTheTotal(t *testing.T) {
	foundUsers := []*domain.User{{ID: 1}, {ID: 5}}
	fake := &fakeRepository{
		getUsersFunc: func(context.Context, *repository.UserFilters) ([]*domain.User, int64, error) {
			return foundUsers, 42, nil
		},
	}

	response, err := newTestService(fake).GetUsers(context.Background(), &domain.GetUsersRequest{
		UsernameContains: " ann ",
		Countries:        []string{" Poland", "", "  ", "Italy "},
		IsActive:         boolPtr(false),
		Limit:            20,
		Offset:           40,
		SortBy:           domain.UserSortByJoinedAt,
		SortOrder:        domain.SortOrderDesc,
	})
	if err != nil {
		t.Fatalf("GetUsers: %v", err)
	}

	// the total counts all matching users, not only the page
	if !reflect.DeepEqual(response.Users, foundUsers) || response.Total != 42 {
		t.Errorf("response = %+v, want the repository's page and total 42", response)
	}

	// nothing is trimmed or dropped: an empty country matches the users without a country
	want := &repository.UserFilters{
		UsernameContains: " ann ",
		Countries:        []string{" Poland", "", "  ", "Italy "},
		IsActive:         boolPtr(false),
		Limit:            20,
		Offset:           40,
		SortBy:           domain.UserSortByJoinedAt,
		SortOrder:        domain.SortOrderDesc,
	}
	if !reflect.DeepEqual(fake.receivedUserFilters, want) {
		t.Errorf("repository received %+v, want %+v", fake.receivedUserFilters, want)
	}
}

func TestService_GetUsers_AnEmptyRequestAsksForEveryone(t *testing.T) {
	fake := &fakeRepository{
		getUsersFunc: func(context.Context, *repository.UserFilters) ([]*domain.User, int64, error) { return nil, 0, nil },
	}

	if _, err := newTestService(fake).GetUsers(context.Background(), &domain.GetUsersRequest{}); err != nil {
		t.Fatalf("GetUsers: %v", err)
	}

	want := &repository.UserFilters{}
	if !reflect.DeepEqual(fake.receivedUserFilters, want) {
		t.Errorf("repository received %+v, want empty filters %+v (all users, default page)", fake.receivedUserFilters, want)
	}
}

func TestService_GetUsers_RepositoryErrors(t *testing.T) {
	tests := []struct {
		name            string
		repositoryError error
		wantCode        codes.Code
	}{
		{"timeout", fmt.Errorf("query: %w", context.DeadlineExceeded), codes.DeadlineExceeded},
		{"other failure", errors.New("connection refused"), codes.Internal},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			fake := &fakeRepository{
				getUsersFunc: func(context.Context, *repository.UserFilters) ([]*domain.User, int64, error) {
					return nil, 0, testCase.repositoryError
				},
			}

			_, err := newTestService(fake).GetUsers(context.Background(), &domain.GetUsersRequest{})

			if got := codeOf(err); got != testCase.wantCode {
				t.Errorf("code = %v, want %v (err=%v)", got, testCase.wantCode, err)
			}
		})
	}
}
