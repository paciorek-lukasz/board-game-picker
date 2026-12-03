package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/repository"
)

func TestService_AddUser_StoresTheTrimmedProfileAndReturnsTheStoredUser(t *testing.T) {
	storedUser := &domain.User{ID: 7, Username: "Anna", IsActive: true}
	fake := &fakeRepository{
		addUserFunc: func(_ context.Context, _ *domain.NewUser) (*domain.User, error) { return storedUser, nil },
	}

	got, err := newTestService(fake).AddUser(context.Background(), &domain.NewUser{
		Username: "  Anna  ", DisplayName: " Anna K. ", Bio: "\tLoves co-ops\n", Country: " Poland ",
	})
	if err != nil {
		t.Fatalf("AddUser: %v", err)
	}

	if got != storedUser {
		t.Errorf("AddUser returned %+v, want the user returned by the repository %+v", got, storedUser)
	}
	want := domain.NewUser{Username: "Anna", DisplayName: "Anna K.", Bio: "Loves co-ops", Country: "Poland"}
	if fake.receivedNewUser == nil || *fake.receivedNewUser != want {
		t.Errorf("repository received %+v, want the trimmed profile %+v", fake.receivedNewUser, want)
	}
}

func TestService_AddUser_Validation(t *testing.T) {
	tests := []struct {
		name    string
		newUser *domain.NewUser
	}{
		{"nil request", nil},
		{"empty username", &domain.NewUser{Username: ""}},
		{"whitespace username", &domain.NewUser{Username: "   "}},
		{"username too short", &domain.NewUser{Username: "ab"}},
		{"username too long", &domain.NewUser{Username: strings.Repeat("a", 33)}},
		{"space inside the username", &domain.NewUser{Username: "anna kowalska"}},
		{"forbidden character in the username", &domain.NewUser{Username: "anna@home"}},
		{"slash in the username", &domain.NewUser{Username: "anna/admin"}},
		{"display name too long", &domain.NewUser{Username: "anna", DisplayName: strings.Repeat("a", 101)}},
		{"bio too long", &domain.NewUser{Username: "anna", Bio: strings.Repeat("a", 1001)}},
		{"country too long", &domain.NewUser{Username: "anna", Country: strings.Repeat("a", 101)}},
		// limits count characters, not bytes: 101 two-byte letters are too long, 100 are fine
		{"display name too long in characters", &domain.NewUser{Username: "anna", DisplayName: strings.Repeat("ż", 101)}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			fake := &fakeRepository{}

			_, err := newTestService(fake).AddUser(context.Background(), testCase.newUser)

			if got := codeOf(err); got != codes.InvalidArgument {
				t.Errorf("code = %v, want InvalidArgument (err=%v)", got, err)
			}
			if fake.callCounts["AddUser"] != 0 {
				t.Errorf("the repository was called %d times, want 0 for an invalid request", fake.callCounts["AddUser"])
			}
		})
	}
}

func TestService_AddUser_AcceptsValidProfiles(t *testing.T) {
	tests := []struct {
		name    string
		newUser *domain.NewUser
	}{
		{"shortest username", &domain.NewUser{Username: "ann"}},
		{"longest username", &domain.NewUser{Username: strings.Repeat("a", 32)}},
		{"letters, digits and the allowed punctuation", &domain.NewUser{Username: "Anna_K.2-b"}},
		{"letters outside ASCII", &domain.NewUser{Username: "Łukasz"}},
		{"limits of the optional fields", &domain.NewUser{
			Username: "anna", DisplayName: strings.Repeat("ż", 100), Bio: strings.Repeat("a", 1000), Country: strings.Repeat("a", 100),
		}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			fake := &fakeRepository{
				addUserFunc: func(_ context.Context, newUser *domain.NewUser) (*domain.User, error) {
					return &domain.User{ID: 1, Username: newUser.Username}, nil
				},
			}

			if _, err := newTestService(fake).AddUser(context.Background(), testCase.newUser); err != nil {
				t.Errorf("AddUser: %v, want the profile accepted", err)
			}
		})
	}
}

func TestService_AddUser_RepositoryErrors(t *testing.T) {
	tests := []struct {
		name            string
		repositoryError error
		wantCode        codes.Code
	}{
		{"username taken", fmt.Errorf("user %q: %w", "anna", repository.ErrAlreadyExists), codes.AlreadyExists},
		{"deadline exceeded keeps its code", fmt.Errorf("insert: %w", context.DeadlineExceeded), codes.DeadlineExceeded},
		{"cancellation keeps its code", fmt.Errorf("insert: %w", context.Canceled), codes.Canceled},
		{"anything else is internal", errors.New("connection refused"), codes.Internal},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			fake := &fakeRepository{
				addUserFunc: func(context.Context, *domain.NewUser) (*domain.User, error) { return nil, testCase.repositoryError },
			}

			_, err := newTestService(fake).AddUser(context.Background(), &domain.NewUser{Username: "anna"})

			if got := codeOf(err); got != testCase.wantCode {
				t.Errorf("code = %v, want %v (err=%v)", got, testCase.wantCode, err)
			}
		})
	}
}

func TestService_ClientMessagesDoNotLeakStorageDetails(t *testing.T) {
	const secretDetail = "password=hunter2 host=10.0.0.5"
	fake := &fakeRepository{
		addUserFunc: func(context.Context, *domain.NewUser) (*domain.User, error) {
			return nil, errors.New("dial tcp: " + secretDetail)
		},
	}

	_, err := newTestService(fake).AddUser(context.Background(), &domain.NewUser{Username: "anna"})

	clientMessage := status.Convert(err).Message()
	if strings.Contains(clientMessage, secretDetail) || strings.Contains(clientMessage, "dial tcp") {
		t.Errorf("the client message %q leaks storage details", clientMessage)
	}
	// the full cause stays available to the server log through Error()
	if !strings.Contains(err.Error(), secretDetail) {
		t.Errorf("Error() = %q, want the full cause kept for the server log", err.Error())
	}
}
