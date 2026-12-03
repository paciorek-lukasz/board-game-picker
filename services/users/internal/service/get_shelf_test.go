package service

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"google.golang.org/grpc/codes"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/repository"
)

func TestService_GetShelf_RejectsInvalidRequests(t *testing.T) {
	tests := []struct {
		name    string
		request *domain.GetShelfRequest
	}{
		{"nil request", nil},
		{"no user given", &domain.GetShelfRequest{}},
		{"username that is not valid UTF-8", &domain.GetShelfRequest{Ref: domain.UserRef{Username: "ann\xffa"}}},
		{"negative limit", &domain.GetShelfRequest{Ref: domain.UserRef{ID: 1}, Limit: -1}},
		{"negative offset", &domain.GetShelfRequest{Ref: domain.UserRef{ID: 1}, Offset: -1}},
		{"unknown section", &domain.GetShelfRequest{Ref: domain.UserRef{ID: 1}, Section: "borrowed"}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			fake := &fakeRepository{}

			_, err := newTestService(fake).GetShelf(context.Background(), testCase.request)

			if got := codeOf(err); got != codes.InvalidArgument {
				t.Errorf("code = %v, want InvalidArgument (err=%v)", got, err)
			}
			if fake.callCounts["GetShelf"] != 0 {
				t.Errorf("the repository was called, want no call for an invalid request")
			}
		})
	}
}

func TestService_GetShelf_PassesTheRequestAndReturnsThePageWithTheTotal(t *testing.T) {
	for _, section := range []domain.ShelfSection{"", domain.ShelfSectionOwned, domain.ShelfSectionWishlist} {
		shelfPage := []*domain.ShelfItem{{GameID: 11}, {GameID: 12}}
		fake := &fakeRepository{
			getShelfFunc: func(context.Context, domain.UserRef, *repository.ShelfFilters) ([]*domain.ShelfItem, int64, error) {
				return shelfPage, 30, nil
			},
		}

		response, err := newTestService(fake).GetShelf(context.Background(), &domain.GetShelfRequest{
			Ref: domain.UserRef{Username: " Anna "}, Section: section, Limit: 2, Offset: 4,
		})
		if err != nil {
			t.Fatalf("GetShelf (section %q): %v", section, err)
		}

		// the total counts the whole section, not only the page
		if !reflect.DeepEqual(response.Items, shelfPage) || response.Total != 30 {
			t.Errorf("section %q: response = %+v, want the page and total 30", section, response)
		}
		if fake.receivedRef != (domain.UserRef{Username: " Anna "}) {
			t.Errorf("section %q: repository received %+v, want the username exactly as given", section, fake.receivedRef)
		}
		wantFilters := &repository.ShelfFilters{Section: section, Limit: 2, Offset: 4}
		if !reflect.DeepEqual(fake.receivedShelfFilters, wantFilters) {
			t.Errorf("section %q: repository received %+v, want %+v", section, fake.receivedShelfFilters, wantFilters)
		}
	}
}

func TestService_GetShelf_RepositoryErrors(t *testing.T) {
	fake := &fakeRepository{
		getShelfFunc: func(context.Context, domain.UserRef, *repository.ShelfFilters) ([]*domain.ShelfItem, int64, error) {
			return nil, 0, fmt.Errorf("user id=9: %w", repository.ErrNotFound)
		},
	}

	_, err := newTestService(fake).GetShelf(context.Background(), &domain.GetShelfRequest{Ref: domain.UserRef{ID: 9}})

	if got := codeOf(err); got != codes.NotFound {
		t.Errorf("code = %v, want NotFound (err=%v)", got, err)
	}
}
