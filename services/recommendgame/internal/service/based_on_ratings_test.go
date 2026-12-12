package service

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
)

// ratedCatalog answers a query by ids from known, and any other query like pagedCatalog.
type ratedCatalog struct {
	pagedCatalog
	known     []domain.Game
	idQueries [][]int64
}

func (catalog *ratedCatalog) GetGames(ctx context.Context, query domain.GameQuery) ([]domain.Game, int64, error) {
	if query.IDs == nil {
		return catalog.pagedCatalog.GetGames(ctx, query)
	}
	catalog.idQueries = append(catalog.idQueries, query.IDs)
	if catalog.baseError != nil {
		return nil, 0, catalog.baseError
	}
	// a game of the known ones hides a candidate with the same id
	var found []domain.Game
	seen := map[int64]bool{}
	for _, game := range slices.Concat(catalog.known, catalog.candidates) {
		if slices.Contains(query.IDs, game.ID) && !seen[game.ID] {
			seen[game.ID] = true
			found = append(found, game)
		}
	}
	return found, int64(len(found)), nil
}

// ratedShelf puts the games 1001, 1002, ... on a shelf with the given ratings.
func ratedShelf(ratings ...int32) *fakeShelves {
	shelves := &fakeShelves{}
	for position, rating := range ratings {
		shelves.items = append(shelves.items, domain.ShelfItem{
			GameID: int64(1001 + position), Section: domain.ShelfSectionOwned, Rating: rating,
		})
	}
	return shelves
}

func likedGames() []domain.Game {
	return []domain.Game{
		{ID: 1001, Categories: []string{"Economic"}, Mechanics: []string{"Deck Building"}},
		{ID: 1002, Categories: []string{"Party"}, Mechanics: []string{"Voting"}},
		{ID: 1003, Categories: []string{"Economic", "War"}},
	}
}

func askBasedOnRatings(shelves ShelfSource, catalog GameSource, minRating *int32) ([]domain.Game, error) {
	return newTestService(shelves, catalog, nil).GetBasedOnRatings(context.Background(),
		&domain.BasedOnRatingsRequest{UserID: 5, MinRating: minRating})
}

func TestGetBasedOnRatings_RecommendsGamesNotOnTheShelf(t *testing.T) {
	shelves := ratedShelf(7, 9, 10, 3, 0)
	// the second liked game is on the wishlist: every section counts
	shelves.items[1].Section = domain.ShelfSectionWishlist
	catalog := &ratedCatalog{known: likedGames()}
	catalog.candidates = economicGames(1200)
	catalog.candidates[1100] = domain.Game{ID: 2000, Categories: []string{"Party"}, Mechanics: []string{"Voting"}}
	// on the shelf with a low rating and without one: not recommended either
	catalog.candidates[0].ID, catalog.candidates[1].ID = 1004, 1005

	got, err := askBasedOnRatings(shelves, catalog, nil)

	if err != nil || len(got) != 10 || got[0].ID != 2000 {
		t.Fatalf("got (%v, %v), want 10 games, 2000 first", recommendedIDs(got), err)
	}
	for _, id := range recommendedIDs(got) {
		if id >= 1001 && id <= 1005 {
			t.Errorf("game %d is on the shelf", id)
		}
	}
	if shelves.gotUserID != 5 || shelves.gotSection != domain.ShelfSectionAll {
		t.Errorf("shelf of user %d, section %q, want user 5, the whole shelf", shelves.gotUserID, shelves.gotSection)
	}
	// the liked games first, then the ten games of the answer
	if len(catalog.idQueries) != 2 || !reflect.DeepEqual(catalog.idQueries[0], []int64{1001, 1002, 1003}) || len(catalog.idQueries[1]) != 10 {
		t.Errorf("games asked by id = %v, want the 3 liked games and then 10 games of the answer", catalog.idQueries)
	}
	if len(catalog.pageQueries) != 3 {
		t.Fatalf("%d pages asked, want 3", len(catalog.pageQueries))
	}
	wantQuery := domain.GameQuery{Types: []string{"boardgame"}, Limit: 500}
	slices.SortFunc(catalog.pageQueries, func(first, second domain.GameQuery) int { return int(first.Offset - second.Offset) })
	if !reflect.DeepEqual(catalog.pageQueries[0], wantQuery) {
		t.Errorf("query = %+v, want %+v", catalog.pageQueries[0], wantQuery)
	}
}

func TestGetBasedOnRatings_AsksForLikedGamesInBatches(t *testing.T) {
	ratings := slices.Repeat([]int32{8}, 1100)
	catalog := &ratedCatalog{known: likedGames()}

	_, err := askBasedOnRatings(ratedShelf(ratings...), catalog, nil)

	var sizes []int
	for _, query := range catalog.idQueries {
		sizes = append(sizes, len(query))
	}
	if err != nil || !reflect.DeepEqual(sizes, []int{500, 500, 100}) {
		t.Errorf("batches = %v (%v), want 500, 500, 100", sizes, err)
	}
}

func TestGetBasedOnRatings_NeedsThreeLikedGames(t *testing.T) {
	tests := []struct {
		name        string
		ratings     []int32
		known       []domain.Game
		minRating   *int32
		wantMessage string
		wantLiked   string
	}{
		{name: "empty shelf", wantLiked: "0",
			wantMessage: "rate 3 more games at least 7: recommendations need 3 such games, you have 0"},
		{name: "6 is below the default of 7", ratings: []int32{7, 6, 6}, known: likedGames(), wantLiked: "1",
			wantMessage: "rate 2 more games at least 7: recommendations need 3 such games, you have 1"},
		{name: "own threshold", ratings: []int32{9, 9, 8}, known: likedGames(), minRating: numberPointer(9), wantLiked: "2",
			wantMessage: "rate 1 more game at least 9: recommendations need 3 such games, you have 2"},
		{name: "a game the catalog no longer has does not count", ratings: []int32{8, 8, 8}, known: likedGames()[:2], wantLiked: "2",
			wantMessage: "rate 1 more game at least 7: recommendations need 3 such games, you have 2"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			catalog := &ratedCatalog{known: tt.known}

			got, err := askBasedOnRatings(ratedShelf(tt.ratings...), catalog, tt.minRating)

			answer := status.Convert(err)
			if answer.Code() != codes.FailedPrecondition || answer.Message() != tt.wantMessage || got != nil {
				t.Fatalf("got (%v, %v %q), want FailedPrecondition %q", got, answer.Code(), answer.Message(), tt.wantMessage)
			}
			info, ok := answer.Details()[0].(*errdetails.ErrorInfo)
			if !ok || info.GetReason() != "NOT_ENOUGH_RATINGS" || info.GetMetadata()["liked_games"] != tt.wantLiked ||
				info.GetMetadata()["required_games"] != "3" {
				t.Errorf("details = %v", answer.Details())
			}
			if len(catalog.pageQueries) != 0 {
				t.Errorf("candidates were asked for")
			}
		})
	}
}

func TestGetBasedOnRatings_LikedGamesWithoutCategoriesGiveNothing(t *testing.T) {
	// a query without categories would match the whole catalog
	catalog := &ratedCatalog{known: []domain.Game{{ID: 1001}, {ID: 1002}, {ID: 1003}}}

	got, err := askBasedOnRatings(ratedShelf(8, 8, 8), catalog, nil)

	if err != nil || len(got) != 0 || len(catalog.pageQueries) != 0 {
		t.Errorf("got (%v, %v) after %d page queries, want nothing", got, err, len(catalog.pageQueries))
	}
}

func TestGetBasedOnRatings_RejectsABadRequest(t *testing.T) {
	tests := []struct {
		request    *domain.BasedOnRatingsRequest
		wantFields []string
	}{
		{request: nil, wantFields: []string{"request"}},
		{request: &domain.BasedOnRatingsRequest{UserID: 0, MinRating: numberPointer(0)}, wantFields: []string{"user_id", "min_rating"}},
		{request: &domain.BasedOnRatingsRequest{UserID: 5, MinRating: numberPointer(11)}, wantFields: []string{"min_rating"}},
	}

	for _, tt := range tests {
		shelves := ratedShelf()

		_, err := newTestService(shelves, &ratedCatalog{}, nil).GetBasedOnRatings(context.Background(), tt.request)

		if status.Code(err) != codes.InvalidArgument || !reflect.DeepEqual(violatedFields(err), tt.wantFields) || shelves.calls != 0 {
			t.Errorf("%+v: got %v, want InvalidArgument about %v and no calls", tt.request, err, tt.wantFields)
		}
	}
}

func TestGetBasedOnRatings_Failures(t *testing.T) {
	catalogDown := fmt.Errorf("%w: x", domain.ErrCatalogUnavailable)
	tests := []struct {
		name       string
		shelfError error
		byIDError  error
		pageError  error
		wantCode   codes.Code
	}{
		{name: "unknown user", shelfError: domain.ErrUserNotFound, wantCode: codes.NotFound},
		{name: "users down", shelfError: fmt.Errorf("%w: x", domain.ErrUsersUnavailable), wantCode: codes.Unavailable},
		{name: "catalog down for the liked games", byIDError: catalogDown, wantCode: codes.Unavailable},
		{name: "catalog down for the candidates", pageError: catalogDown, wantCode: codes.Unavailable},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shelves := ratedShelf(8, 8, 8)
			shelves.err = tt.shelfError
			catalog := &ratedCatalog{known: likedGames()}
			catalog.baseError, catalog.pageError = tt.byIDError, tt.pageError

			got, err := askBasedOnRatings(shelves, catalog, nil)

			if status.Code(err) != tt.wantCode || got != nil {
				t.Errorf("got (%v, %v), want code %v", got, err, tt.wantCode)
			}
		})
	}
}

func TestGetBasedOnRatings_HasATimeBudget(t *testing.T) {
	catalog := &ratedCatalog{known: likedGames()}
	catalog.block = true

	_, err := New(ratedShelf(8, 8, 8), catalog, 50*time.Millisecond).
		GetBasedOnRatings(context.Background(), &domain.BasedOnRatingsRequest{UserID: 5})

	if status.Code(err) != codes.DeadlineExceeded {
		t.Errorf("err = %v, want DeadlineExceeded", err)
	}
}
