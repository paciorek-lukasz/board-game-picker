package service

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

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

// violationsOf returns the field violations attached to a status error (empty if none).
func violationsOf(err error) []*errdetails.BadRequest_FieldViolation {
	for _, detail := range status.Convert(err).Details() {
		if badRequest, isBadRequest := detail.(*errdetails.BadRequest); isBadRequest {
			return badRequest.GetFieldViolations()
		}
	}
	return nil
}

func describeViolations(violations []*errdetails.BadRequest_FieldViolation) []string {
	described := make([]string, 0, len(violations))
	for _, violation := range violations {
		described = append(described, violation.GetField()+": "+violation.GetDescription())
	}
	return described
}

func TestService_AddToShelf_ChecksTheGameInTheCatalogAndStoresIt(t *testing.T) {
	fake := &fakeRepository{
		addToShelfFunc: func(context.Context, domain.UserRef, domain.ShelfSection, *domain.ShelfItemInput) (*domain.ShelfItem, error) {
			return &domain.ShelfItem{GameID: 100}, nil
		},
	}
	checker := &fakeGameChecker{}

	_, err := New(fake, checker).AddToShelf(context.Background(), domain.UserRef{ID: 1}, domain.ShelfSectionOwned, &domain.ShelfItemInput{GameID: 100})
	if err != nil {
		t.Fatalf("AddToShelf: %v", err)
	}

	if !reflect.DeepEqual(checker.receivedGameIDs, []int64{100}) || fake.callCounts["AddToShelf"] != 1 {
		t.Errorf("catalog was asked about %v and the repository was called %d times, want game 100 and one store",
			checker.receivedGameIDs, fake.callCounts["AddToShelf"])
	}
}

func TestService_AddToShelf_DoesNotAskTheCatalogAboutAnInvalidRequest(t *testing.T) {
	checker := &fakeGameChecker{}

	_, err := New(&fakeRepository{}, checker).AddToShelf(context.Background(), domain.UserRef{ID: 1}, "borrowed", &domain.ShelfItemInput{GameID: 100})

	if got := codeOf(err); got != codes.InvalidArgument || len(checker.receivedGameIDs) != 0 {
		t.Errorf("code = %v, catalog calls = %v, want InvalidArgument and no catalog call", got, checker.receivedGameIDs)
	}
}

func TestService_AddToShelf_ReportsEveryProblemWhenTheGameIsMissing(t *testing.T) {
	tests := []struct {
		name           string
		userLookup     func(context.Context, domain.UserRef) (*domain.User, error)
		wantCode       codes.Code
		wantViolations []string
	}{
		{
			name: "only the game is missing",
			userLookup: func(context.Context, domain.UserRef) (*domain.User, error) {
				return &domain.User{ID: 1, IsActive: true}, nil
			},
			wantCode:       codes.InvalidArgument,
			wantViolations: []string{"item.game_id: game 100 does not exist in the catalog"},
		},
		{
			name:       "the user is missing too",
			userLookup: func(context.Context, domain.UserRef) (*domain.User, error) { return nil, repository.ErrNotFound },
			wantCode:   codes.NotFound,
			wantViolations: []string{
				"user: user not found",
				"item.game_id: game 100 does not exist in the catalog",
			},
		},
		{
			name: "the user is archived too",
			userLookup: func(context.Context, domain.UserRef) (*domain.User, error) {
				return &domain.User{ID: 1, IsActive: false}, nil
			},
			wantCode: codes.FailedPrecondition,
			wantViolations: []string{
				"user: user is archived",
				"item.game_id: game 100 does not exist in the catalog",
			},
		},
		{
			// the lookup is only there to give a fuller answer; its failure must not hide the game problem
			name: "the user lookup fails",
			userLookup: func(context.Context, domain.UserRef) (*domain.User, error) {
				return nil, errors.New("connection refused")
			},
			wantCode:       codes.InvalidArgument,
			wantViolations: []string{"item.game_id: game 100 does not exist in the catalog"},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			fake := &fakeRepository{getUserFunc: testCase.userLookup}
			checker := &fakeGameChecker{gameExistsFunc: func(context.Context, int64) (bool, error) { return false, nil }}

			_, err := New(fake, checker).AddToShelf(context.Background(), domain.UserRef{ID: 1}, domain.ShelfSectionOwned, &domain.ShelfItemInput{GameID: 100})

			if got := codeOf(err); got != testCase.wantCode {
				t.Fatalf("code = %v, want %v (err=%v)", got, testCase.wantCode, err)
			}
			if got := describeViolations(violationsOf(err)); !reflect.DeepEqual(got, testCase.wantViolations) {
				t.Errorf("violations = %q, want %q", got, testCase.wantViolations)
			}
			for _, violation := range testCase.wantViolations {
				if message := status.Convert(err).Message(); !strings.Contains(message, strings.SplitN(violation, ": ", 2)[1]) {
					t.Errorf("message %q does not mention %q", message, violation)
				}
			}
			if fake.callCounts["AddToShelf"] != 0 {
				t.Errorf("the repository stored the item although the game does not exist")
			}
		})
	}
}

func TestService_AddToShelf_WhenTheCatalogIsUnavailableTheAnswerIsUnknown(t *testing.T) {
	catalogFailure := fmt.Errorf("dial tcp 10.0.0.5:50051: connection refused: %w", domain.ErrGameCatalogUnavailable)
	fake := &fakeRepository{}
	checker := &fakeGameChecker{gameExistsFunc: func(context.Context, int64) (bool, error) { return false, catalogFailure }}

	_, err := New(fake, checker).AddToShelf(context.Background(), domain.UserRef{ID: 1}, domain.ShelfSectionOwned, &domain.ShelfItemInput{GameID: 100})

	if got := codeOf(err); got != codes.Unavailable {
		t.Fatalf("code = %v, want Unavailable (err=%v)", got, err)
	}
	if message := status.Convert(err).Message(); strings.Contains(message, "10.0.0.5") {
		t.Errorf("message %q leaks the address of the catalog", message)
	}
	if !errors.Is(err, catalogFailure) {
		t.Errorf("the cause is lost, want it kept for the logs")
	}
	// the game may exist, so neither the user lookup nor the store may happen
	if fake.callCounts["GetUser"] != 0 || fake.callCounts["AddToShelf"] != 0 {
		t.Errorf("repository calls = %v, want none", fake.callCounts)
	}
}

// A failure that is not an outage (the catalog rejected the call, say because of a wrong
// address or missing permissions) will not go away by waiting, so the client must not be told
// to retry: it is an internal error, and the details are only in the logs.
func TestService_AddToShelf_AnUnexpectedCatalogFailureIsAnInternalError(t *testing.T) {
	unexpectedFailure := errors.New("rpc error: code = PermissionDenied desc = caller 10.0.0.9 is not allowed")
	fake := &fakeRepository{}
	checker := &fakeGameChecker{gameExistsFunc: func(context.Context, int64) (bool, error) { return false, unexpectedFailure }}

	_, err := New(fake, checker).AddToShelf(context.Background(), domain.UserRef{ID: 1}, domain.ShelfSectionOwned, &domain.ShelfItemInput{GameID: 100})

	if got := codeOf(err); got != codes.Internal {
		t.Fatalf("code = %v, want Internal (err=%v)", got, err)
	}
	if message := status.Convert(err).Message(); strings.Contains(message, "10.0.0.9") || strings.Contains(message, "PermissionDenied") {
		t.Errorf("message %q leaks the failure of the catalog", message)
	}
	if !errors.Is(err, unexpectedFailure) {
		t.Errorf("the cause is lost, want it kept for the logs")
	}
	if fake.callCounts["GetUser"] != 0 || fake.callCounts["AddToShelf"] != 0 {
		t.Errorf("repository calls = %v, want none", fake.callCounts)
	}
}

func TestService_AddToShelf_KeepsTheCodeWhenTheCallerGaveUp(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	checker := &fakeGameChecker{gameExistsFunc: func(ctx context.Context, _ int64) (bool, error) { return false, ctx.Err() }}

	_, err := New(&fakeRepository{}, checker).AddToShelf(ctx, domain.UserRef{ID: 1}, domain.ShelfSectionOwned, &domain.ShelfItemInput{GameID: 100})

	if got := codeOf(err); got != codes.Canceled {
		t.Errorf("code = %v, want Canceled (the client left, the catalog is not to blame)", got)
	}
}
