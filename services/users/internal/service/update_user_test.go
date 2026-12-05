package service

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/repository"
)

func TestService_UpdateUser_RejectsInvalidRequests(t *testing.T) {
	validRef := domain.UserRef{ID: 1}

	tests := []struct {
		name       string
		ref        domain.UserRef
		userUpdate *domain.UserUpdate
	}{
		{"no user given", domain.UserRef{}, &domain.UserUpdate{Bio: stringPtr("x")}},
		{"username that is not valid UTF-8", domain.UserRef{Username: "ann\xffa"}, &domain.UserUpdate{Bio: stringPtr("x")}},
		{"nil update", validRef, nil},
		{"update without any field", validRef, &domain.UserUpdate{}},
		{"display name too long", validRef, &domain.UserUpdate{DisplayName: stringPtr(strings.Repeat("a", 101))}},
		{"bio too long", validRef, &domain.UserUpdate{Bio: stringPtr(strings.Repeat("a", 1001))}},
		{"country too long", validRef, &domain.UserUpdate{Country: stringPtr(strings.Repeat("a", 101))}},
		{"display name with surrounding whitespace", validRef, &domain.UserUpdate{DisplayName: stringPtr(" Anna")}},
		{"display name with a line break", validRef, &domain.UserUpdate{DisplayName: stringPtr("Anna\nK.")}},
		{"display name with a Unicode line separator", validRef, &domain.UserUpdate{DisplayName: stringPtr("Anna\u2028K.")}},
		{"country with a Unicode paragraph separator", validRef, &domain.UserUpdate{Country: stringPtr("Po\u2029land")}},
		{"country with surrounding whitespace", validRef, &domain.UserUpdate{Country: stringPtr("Poland ")}},
		{"bio with a control character", validRef, &domain.UserUpdate{Bio: stringPtr("bell\x07")}},
		{"bio that is not valid UTF-8", validRef, &domain.UserUpdate{Bio: stringPtr("a\xffb")}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			fake := &fakeRepository{}

			_, err := newTestService(fake).UpdateUser(context.Background(), testCase.ref, testCase.userUpdate)

			if got := codeOf(err); got != codes.InvalidArgument {
				t.Errorf("code = %v, want InvalidArgument (err=%v)", got, err)
			}
			if fake.callCounts["UpdateUser"] != 0 {
				t.Errorf("the repository was called, want no call for an invalid request")
			}
		})
	}
}

func TestService_UpdateUser_PassesOnlyTheGivenFieldsExactlyAsGiven(t *testing.T) {
	updatedUser := &domain.User{ID: 4, Username: "Anna"}
	fake := &fakeRepository{
		updateUserFunc: func(context.Context, domain.UserRef, *domain.UserUpdate) (*domain.User, error) {
			return updatedUser, nil
		},
	}

	got, err := newTestService(fake).UpdateUser(context.Background(), domain.UserRef{Username: " Anna "}, &domain.UserUpdate{
		DisplayName: stringPtr("Anna K."),
		Bio:         stringPtr("  line one\nline two\n"), // free text keeps its spaces and line breaks
		IsActive:    boolPtr(false),
	})
	if err != nil {
		t.Fatalf("UpdateUser: %v", err)
	}

	if got != updatedUser {
		t.Errorf("UpdateUser returned %+v, want the user returned by the repository", got)
	}
	if fake.receivedRef != (domain.UserRef{Username: " Anna "}) {
		t.Errorf("repository received %+v, want the username exactly as given", fake.receivedRef)
	}
	want := &domain.UserUpdate{DisplayName: stringPtr("Anna K."), Bio: stringPtr("  line one\nline two\n"), IsActive: boolPtr(false)}
	if !reflect.DeepEqual(fake.receivedUserUpdate, want) {
		t.Errorf("repository received %+v, want %+v (the country was not given, so it stays nil)", fake.receivedUserUpdate, want)
	}
}

func TestService_UpdateUser_ChangingOnlyTheStateIsAnUpdate(t *testing.T) {
	fake := &fakeRepository{
		updateUserFunc: func(context.Context, domain.UserRef, *domain.UserUpdate) (*domain.User, error) {
			return &domain.User{ID: 1, IsActive: true}, nil
		},
	}

	if _, err := newTestService(fake).UpdateUser(context.Background(), domain.UserRef{ID: 1}, &domain.UserUpdate{IsActive: boolPtr(true)}); err != nil {
		t.Errorf("restoring a user (only is_active set): %v, want it accepted", err)
	}
}

func TestService_UpdateUser_RepositoryErrors(t *testing.T) {
	fake := &fakeRepository{
		updateUserFunc: func(context.Context, domain.UserRef, *domain.UserUpdate) (*domain.User, error) {
			return nil, fmt.Errorf("user id=9: %w", repository.ErrNotFound)
		},
	}

	_, err := newTestService(fake).UpdateUser(context.Background(), domain.UserRef{ID: 9}, &domain.UserUpdate{Bio: stringPtr("x")})

	if got := codeOf(err); got != codes.NotFound {
		t.Errorf("code = %v, want NotFound (err=%v)", got, err)
	}
}

func TestService_UpdateUser_AnEmptyStringClearsAField(t *testing.T) {
	fake := &fakeRepository{
		updateUserFunc: func(context.Context, domain.UserRef, *domain.UserUpdate) (*domain.User, error) {
			return &domain.User{ID: 1}, nil
		},
	}

	if _, err := newTestService(fake).UpdateUser(context.Background(), domain.UserRef{ID: 1},
		&domain.UserUpdate{Bio: stringPtr(""), Country: stringPtr("")}); err != nil {
		t.Fatalf("UpdateUser: %v", err)
	}

	want := &domain.UserUpdate{Bio: stringPtr(""), Country: stringPtr("")}
	if !reflect.DeepEqual(fake.receivedUserUpdate, want) {
		t.Errorf("repository received %+v, want %+v (empty strings are values that clear the fields)", fake.receivedUserUpdate, want)
	}
}
