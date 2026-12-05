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

func TestService_AddUser_StoresTheProfileExactlyAsGiven(t *testing.T) {
	storedUser := &domain.User{ID: 7, Username: "Anna", IsActive: true}
	fake := &fakeRepository{
		addUserFunc: func(_ context.Context, _ *domain.NewUser) (*domain.User, error) { return storedUser, nil },
	}
	// a bio may have several lines and indentation: nothing is trimmed or rewritten
	givenProfile := domain.NewUser{Username: "Anna", DisplayName: "Łukasz Żółć", Bio: "  Loves co-ops\n\tand dice\n", Country: "Poland"}

	got, err := newTestService(fake).AddUser(context.Background(), &givenProfile)
	if err != nil {
		t.Fatalf("AddUser: %v", err)
	}

	if got != storedUser {
		t.Errorf("AddUser returned %+v, want the user returned by the repository %+v", got, storedUser)
	}
	if fake.receivedNewUser == nil || *fake.receivedNewUser != givenProfile {
		t.Errorf("repository received %+v, want the profile unchanged %+v", fake.receivedNewUser, givenProfile)
	}
}

func TestService_AddUser_RejectsInvalidProfilesAndExplainsWhy(t *testing.T) {
	tests := []struct {
		name            string
		newUser         *domain.NewUser
		wantMessagePart string
	}{
		{"nil request", nil, "missing request"},
		{"empty username", &domain.NewUser{Username: ""}, "got 0"},
		{"username too short", &domain.NewUser{Username: "ab"}, "got 2"},
		{"username too long", &domain.NewUser{Username: strings.Repeat("a", 33)}, "got 33"},
		{"space inside the username", &domain.NewUser{Username: "anna kowalska"}, "whitespace"},
		{"space at the start of the username", &domain.NewUser{Username: " anna"}, "whitespace"},
		{"space at the end of the username", &domain.NewUser{Username: "anna "}, "whitespace"},
		{"tab in the username", &domain.NewUser{Username: "anna\tk"}, "whitespace"},
		{"forbidden character in the username", &domain.NewUser{Username: "anna@home"}, "'@'"},
		{"slash in the username", &domain.NewUser{Username: "anna/admin"}, "'/'"},
		{"letter outside ASCII in the username", &domain.NewUser{Username: "Łukasz"}, "'Ł'"},
		{"username that is not valid UTF-8", &domain.NewUser{Username: "ann\xffa"}, "UTF-8"},
		{"display name too long", &domain.NewUser{Username: "anna", DisplayName: strings.Repeat("a", 101)}, "display name is too long: 101 characters, at most 100"},
		{"display name too long in characters", &domain.NewUser{Username: "anna", DisplayName: strings.Repeat("ż", 101)}, "101 characters"},
		{"display name with surrounding whitespace", &domain.NewUser{Username: "anna", DisplayName: " Anna"}, "display name must not start or end with whitespace"},
		{"display name with a line break", &domain.NewUser{Username: "anna", DisplayName: "Anna\nK."}, "display name must not contain control characters or line breaks"},
		{"display name with a Unicode line separator", &domain.NewUser{Username: "anna", DisplayName: "Anna\u2028K."}, "display name must not contain control characters or line breaks"},
		{"display name with a Unicode paragraph separator", &domain.NewUser{Username: "anna", DisplayName: "Anna\u2029K."}, "display name must not contain control characters or line breaks"},
		{"country with a Unicode line separator", &domain.NewUser{Username: "anna", Country: "Po\u2028land"}, "country must not contain control characters or line breaks"},
		{"display name that is not valid UTF-8", &domain.NewUser{Username: "anna", DisplayName: "An\xffna"}, "display name is not valid UTF-8"},
		{"country with surrounding whitespace", &domain.NewUser{Username: "anna", Country: "Poland "}, "country must not start or end with whitespace"},
		{"country too long", &domain.NewUser{Username: "anna", Country: strings.Repeat("a", 101)}, "country is too long: 101 characters, at most 100"},
		{"bio too long", &domain.NewUser{Username: "anna", Bio: strings.Repeat("a", 1001)}, "bio is too long: 1001 characters, at most 1000"},
		{"bio with a control character", &domain.NewUser{Username: "anna", Bio: "bell\x07"}, "bio must not contain control characters"},
		{"bio with a NUL byte", &domain.NewUser{Username: "anna", Bio: "a\x00b"}, "bio must not contain control characters"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			fake := &fakeRepository{}

			_, err := newTestService(fake).AddUser(context.Background(), testCase.newUser)

			if got := codeOf(err); got != codes.InvalidArgument {
				t.Fatalf("code = %v, want InvalidArgument (err=%v)", got, err)
			}
			if message := status.Convert(err).Message(); !strings.Contains(message, testCase.wantMessagePart) {
				t.Errorf("message = %q, want it to explain the problem with %q", message, testCase.wantMessagePart)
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
		{"ASCII letters, digits and the allowed punctuation", &domain.NewUser{Username: "Anna_K.2-b"}},
		{"letters outside ASCII in the display name", &domain.NewUser{Username: "lukasz", DisplayName: "Łukasz Żółć"}},
		{"limits of the optional fields", &domain.NewUser{
			Username: "anna", DisplayName: strings.Repeat("ż", 100), Bio: strings.Repeat("a", 1000), Country: strings.Repeat("a", 100),
		}},
		{"line breaks and tabs in the bio", &domain.NewUser{Username: "anna", Bio: "line one\r\nline two\n\tindented"}},
		{"empty optional fields", &domain.NewUser{Username: "anna", DisplayName: "", Bio: "", Country: ""}},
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
