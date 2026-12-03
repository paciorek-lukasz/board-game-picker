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

func TestService_AddToShelf_RejectsInvalidRequests(t *testing.T) {
	validRef := domain.UserRef{ID: 1}
	validInput := &domain.ShelfItemInput{GameID: 100}

	tests := []struct {
		name    string
		ref     domain.UserRef
		section domain.ShelfSection
		input   *domain.ShelfItemInput
	}{
		{"no user given", domain.UserRef{}, domain.ShelfSectionOwned, validInput},
		{"username that is not valid UTF-8", domain.UserRef{Username: "ann\xffa"}, domain.ShelfSectionOwned, validInput},
		{"nil item", validRef, domain.ShelfSectionOwned, nil},
		{"section missing", validRef, "", validInput},
		{"unknown section", validRef, "borrowed", validInput},
		{"game id zero", validRef, domain.ShelfSectionOwned, &domain.ShelfItemInput{GameID: 0}},
		{"negative game id", validRef, domain.ShelfSectionOwned, &domain.ShelfItemInput{GameID: -3}},
		{"rating above 10", validRef, domain.ShelfSectionOwned, &domain.ShelfItemInput{GameID: 100, Rating: int32Ptr(11)}},
		{"negative rating", validRef, domain.ShelfSectionOwned, &domain.ShelfItemInput{GameID: 100, Rating: int32Ptr(-1)}},
		{"notes too long", validRef, domain.ShelfSectionOwned, &domain.ShelfItemInput{GameID: 100, Notes: stringPtr(strings.Repeat("a", 1001))}},
		{"notes with a control character", validRef, domain.ShelfSectionOwned, &domain.ShelfItemInput{GameID: 100, Notes: stringPtr("bell\x07")}},
		{"notes that are not valid UTF-8", validRef, domain.ShelfSectionOwned, &domain.ShelfItemInput{GameID: 100, Notes: stringPtr("a\xffb")}},
		{"notes too long in characters", validRef, domain.ShelfSectionOwned, &domain.ShelfItemInput{GameID: 100, Notes: stringPtr(strings.Repeat("ż", 1001))}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			fake := &fakeRepository{}

			_, err := newTestService(fake).AddToShelf(context.Background(), testCase.ref, testCase.section, testCase.input)

			if got := codeOf(err); got != codes.InvalidArgument {
				t.Errorf("code = %v, want InvalidArgument (err=%v)", got, err)
			}
			if fake.callCounts["AddToShelf"] != 0 {
				t.Errorf("the repository was called, want no call for an invalid request")
			}
		})
	}
}

func TestService_AddToShelf_AcceptsTheLimitsOfTheFields(t *testing.T) {
	fake := &fakeRepository{
		addToShelfFunc: func(context.Context, domain.UserRef, domain.ShelfSection, *domain.ShelfItemInput) (*domain.ShelfItem, error) {
			return &domain.ShelfItem{GameID: 100}, nil
		},
	}

	for _, input := range []*domain.ShelfItemInput{
		{GameID: 1, Rating: int32Ptr(0)},  // 0 clears the rating
		{GameID: 1, Rating: int32Ptr(10)}, // the highest rating
		{GameID: 1, Notes: stringPtr(strings.Repeat("ż", 1000))},
		{GameID: 1, Notes: stringPtr("first line\n\tindented second line\r\n")}, // line breaks and tabs are fine
		{GameID: 1, Notes: stringPtr("")},                                       // an empty string clears the notes
	} {
		if _, err := newTestService(fake).AddToShelf(context.Background(), domain.UserRef{ID: 1}, domain.ShelfSectionWishlist, input); err != nil {
			t.Errorf("AddToShelf(%+v): %v, want it accepted", input, err)
		}
	}
}

func TestService_AddToShelf_PassesTheItemExactlyAsGivenAndReturnsTheStoredOne(t *testing.T) {
	storedItem := &domain.ShelfItem{GameID: 100, Section: domain.ShelfSectionOwned}
	fake := &fakeRepository{
		addToShelfFunc: func(context.Context, domain.UserRef, domain.ShelfSection, *domain.ShelfItemInput) (*domain.ShelfItem, error) {
			return storedItem, nil
		},
	}

	got, err := newTestService(fake).AddToShelf(context.Background(), domain.UserRef{Username: " Anna "}, domain.ShelfSectionOwned,
		&domain.ShelfItemInput{GameID: 100, Rating: int32Ptr(8), Notes: stringPtr("  Great with four \n")})
	if err != nil {
		t.Fatalf("AddToShelf: %v", err)
	}

	if got != storedItem {
		t.Errorf("AddToShelf returned %+v, want the item returned by the repository", got)
	}
	if fake.receivedRef != (domain.UserRef{Username: " Anna "}) || fake.receivedSection != domain.ShelfSectionOwned {
		t.Errorf("repository received user %+v and section %q, want the username exactly as given and owned", fake.receivedRef, fake.receivedSection)
	}
	wantInput := &domain.ShelfItemInput{GameID: 100, Rating: int32Ptr(8), Notes: stringPtr("  Great with four \n")}
	if !reflect.DeepEqual(fake.receivedShelfInput, wantInput) {
		t.Errorf("repository received %+v, want the input exactly as given %+v", fake.receivedShelfInput, wantInput)
	}
}

func TestService_AddToShelf_FieldsThatAreNotGivenStayUnset(t *testing.T) {
	fake := &fakeRepository{
		addToShelfFunc: func(context.Context, domain.UserRef, domain.ShelfSection, *domain.ShelfItemInput) (*domain.ShelfItem, error) {
			return &domain.ShelfItem{}, nil
		},
	}

	if _, err := newTestService(fake).AddToShelf(context.Background(), domain.UserRef{ID: 1}, domain.ShelfSectionWishlist, &domain.ShelfItemInput{GameID: 7}); err != nil {
		t.Fatalf("AddToShelf: %v", err)
	}

	// nil means "keep the stored value" in the repository, so the service must not turn it into 0 or ""
	if fake.receivedShelfInput.Rating != nil || fake.receivedShelfInput.Notes != nil {
		t.Errorf("repository received %+v, want rating and notes left nil", fake.receivedShelfInput)
	}
}

func TestService_AddToShelf_RepositoryErrors(t *testing.T) {
	tests := []struct {
		name            string
		repositoryError error
		wantCode        codes.Code
	}{
		{"missing user", fmt.Errorf("user id=9: %w", repository.ErrNotFound), codes.NotFound},
		{"archived user", fmt.Errorf("user id=9: %w", repository.ErrUserArchived), codes.FailedPrecondition},
		{"timeout", fmt.Errorf("insert: %w", context.DeadlineExceeded), codes.DeadlineExceeded},
		{"other failure", errors.New("connection refused"), codes.Internal},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			fake := &fakeRepository{
				addToShelfFunc: func(context.Context, domain.UserRef, domain.ShelfSection, *domain.ShelfItemInput) (*domain.ShelfItem, error) {
					return nil, testCase.repositoryError
				},
			}

			_, err := newTestService(fake).AddToShelf(context.Background(), domain.UserRef{ID: 9}, domain.ShelfSectionOwned, &domain.ShelfItemInput{GameID: 1})

			if got := codeOf(err); got != testCase.wantCode {
				t.Errorf("code = %v, want %v (err=%v)", got, testCase.wantCode, err)
			}
		})
	}
}
