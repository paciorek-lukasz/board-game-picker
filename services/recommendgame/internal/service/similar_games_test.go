package service

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
)

// pagedCatalog answers a query by id with base, and any other query with a page of candidates.
type pagedCatalog struct {
	base       domain.Game
	candidates []domain.Game
	baseError  error
	failOffset int32 // the page at this offset fails with pageError
	pageError  error
	block      bool

	mutex       sync.Mutex
	pageQueries []domain.GameQuery
	running     int
	mostAtOnce  int
}

func (catalog *pagedCatalog) GetGameAttributes(context.Context) (domain.GameAttributes, error) {
	return domain.GameAttributes{}, nil
}

func (catalog *pagedCatalog) GetGames(ctx context.Context, query domain.GameQuery) ([]domain.Game, int64, error) {
	if query.IDs != nil {
		if catalog.baseError != nil {
			return nil, 0, catalog.baseError
		}
		if slices.Contains(query.IDs, catalog.base.ID) {
			return []domain.Game{catalog.base}, 1, nil
		}
		return nil, 0, nil
	}

	catalog.mutex.Lock()
	catalog.pageQueries = append(catalog.pageQueries, query)
	catalog.running++
	catalog.mostAtOnce = max(catalog.mostAtOnce, catalog.running)
	catalog.mutex.Unlock()
	defer func() {
		catalog.mutex.Lock()
		catalog.running--
		catalog.mutex.Unlock()
	}()

	if catalog.block {
		<-ctx.Done()
		return nil, 0, fmt.Errorf("%w: %w", domain.ErrCatalogUnavailable, ctx.Err())
	}
	time.Sleep(5 * time.Millisecond) // lets the other pages start meanwhile
	if catalog.pageError != nil && query.Offset == catalog.failOffset {
		return nil, 0, catalog.pageError
	}

	from := min(int(query.Offset), len(catalog.candidates))
	to := min(from+int(query.Limit), len(catalog.candidates))
	return catalog.candidates[from:to], int64(len(catalog.candidates)), nil
}

// economicGames are games 1..count that share nothing but the category with the base game.
func economicGames(count int) []domain.Game {
	var games []domain.Game
	for id := 1; id <= count; id++ {
		games = append(games, domain.Game{ID: int64(id), Categories: []string{"Economic"}, Mechanics: []string{"Other"}})
	}
	return games
}

func baseGame() domain.Game {
	return domain.Game{ID: 100000, Categories: []string{"Economic"}, Mechanics: []string{"Deck Building"}}
}

func TestGetSimilarGames_RejectsABadGameID(t *testing.T) {
	for _, gameID := range []int64{0, -3} {
		catalog := &pagedCatalog{base: baseGame()}

		got, err := newTestService(ownedShelf(), catalog, nil).GetSimilarGames(context.Background(), gameID)

		if status.Code(err) != codes.InvalidArgument || got != nil || !reflect.DeepEqual(violatedFields(err), []string{"game_id"}) {
			t.Errorf("game_id %d: got (%v, %v), want InvalidArgument about game_id", gameID, got, err)
		}
	}
}

func TestGetSimilarGames_UnknownGame(t *testing.T) {
	catalog := &pagedCatalog{base: baseGame()}

	got, err := newTestService(ownedShelf(), catalog, nil).GetSimilarGames(context.Background(), 7)

	if status.Code(err) != codes.NotFound || got != nil || len(catalog.pageQueries) != 0 {
		t.Errorf("got (%v, %v) after %d page queries, want NotFound and no search", got, err, len(catalog.pageQueries))
	}
}

func TestGetSimilarGames_ComparesEveryPageOfTheGamesSharingACategory(t *testing.T) {
	candidates := economicGames(2300)
	// the most similar game is on the last page
	candidates[2299].Mechanics = []string{"Deck Building"}
	catalog := &pagedCatalog{base: baseGame(), candidates: candidates}

	got, err := newTestService(ownedShelf(), catalog, nil).GetSimilarGames(context.Background(), 100000)

	if err != nil || !reflect.DeepEqual(recommendedIDs(got), []int64{2300, 1, 2, 3, 4, 5, 6, 7, 8, 9}) {
		t.Fatalf("got (%v, %v), want game 2300 first, then 1-9", recommendedIDs(got), err)
	}
	slices.SortFunc(catalog.pageQueries, func(first, second domain.GameQuery) int { return int(first.Offset - second.Offset) })
	var want []domain.GameQuery
	for _, offset := range []int32{0, 500, 1000, 1500, 2000} {
		want = append(want, domain.GameQuery{Types: []string{"boardgame"}, Categories: []string{"Economic"}, Limit: 500, Offset: offset})
	}
	if !reflect.DeepEqual(catalog.pageQueries, want) {
		t.Errorf("queries = %+v, want %+v", catalog.pageQueries, want)
	}
	if catalog.mostAtOnce < 2 || catalog.mostAtOnce > maxPagesAtOnce {
		t.Errorf("%d pages were asked for at once, want from 2 to %d", catalog.mostAtOnce, maxPagesAtOnce)
	}
}

func TestGetSimilarGames_AGameRepeatedAcrossPagesIsListedOnce(t *testing.T) {
	// a change in the catalog between two pages can move a game to the next one
	candidates := economicGames(501)
	candidates[500] = candidates[0]

	got, err := newTestService(ownedShelf(), &pagedCatalog{base: baseGame(), candidates: candidates}, nil).
		GetSimilarGames(context.Background(), 100000)

	if err != nil || !reflect.DeepEqual(recommendedIDs(got), []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}) {
		t.Errorf("got (%v, %v), want games 1-10, each once", recommendedIDs(got), err)
	}
}

func TestGetSimilarGames_AGameWithoutCategoriesHasNoSimilarGames(t *testing.T) {
	// a query without categories would match the whole catalog
	catalog := &pagedCatalog{base: domain.Game{ID: 5, Mechanics: []string{"Deck Building"}}, candidates: economicGames(3)}

	got, err := newTestService(ownedShelf(), catalog, nil).GetSimilarGames(context.Background(), 5)

	if err != nil || len(got) != 0 || len(catalog.pageQueries) != 0 {
		t.Errorf("got (%v, %v) after %d page queries, want nothing", got, err, len(catalog.pageQueries))
	}
}

func TestGetSimilarGames_Failures(t *testing.T) {
	outage := fmt.Errorf("%w: x", domain.ErrCatalogUnavailable)
	tests := []struct {
		name     string
		catalog  *pagedCatalog
		wantCode codes.Code
	}{
		{name: "catalog down", catalog: &pagedCatalog{baseError: outage}, wantCode: codes.Unavailable},
		{name: "the first page fails", catalog: &pagedCatalog{pageError: outage, failOffset: 0}, wantCode: codes.Unavailable},
		{name: "a later page fails", catalog: &pagedCatalog{pageError: outage, failOffset: 1000}, wantCode: codes.Unavailable},
		{name: "unexpected answer", catalog: &pagedCatalog{pageError: errors.New("secret"), failOffset: 500}, wantCode: codes.Internal},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.catalog.base, tt.catalog.candidates = baseGame(), economicGames(1200)

			got, err := newTestService(ownedShelf(), tt.catalog, nil).GetSimilarGames(context.Background(), 100000)

			if status.Code(err) != tt.wantCode || got != nil {
				t.Errorf("got (%d games, %v), want code %v and no games", len(got), err, tt.wantCode)
			}
		})
	}
}

func TestGetSimilarGames_HasATimeBudget(t *testing.T) {
	catalog := &pagedCatalog{base: baseGame(), block: true}

	_, err := New(ownedShelf(), catalog, 50*time.Millisecond).GetSimilarGames(context.Background(), 100000)

	if status.Code(err) != codes.DeadlineExceeded {
		t.Errorf("err = %v, want DeadlineExceeded", err)
	}
}
