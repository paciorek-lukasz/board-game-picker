package service

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
)

type fakeShelves struct {
	items []domain.ShelfItem
	err   error
	block bool // wait until the context ends

	started chan struct{} // closed when the shelf is asked for
	waitFor chan struct{} // the answer waits for this to be closed

	gotUserID  int64
	gotSection domain.ShelfSection
	calls      int
}

func (fake *fakeShelves) GetShelf(ctx context.Context, userID int64, section domain.ShelfSection) ([]domain.ShelfItem, error) {
	fake.calls++
	fake.gotUserID, fake.gotSection = userID, section
	if err := meet(ctx, fake.started, fake.waitFor); err != nil {
		return nil, err
	}
	if fake.block {
		<-ctx.Done()
		return nil, fmt.Errorf("%w: %w", domain.ErrUsersUnavailable, ctx.Err())
	}
	return fake.items, fake.err
}

// meet announces that a call started and waits until the other one did too.
func meet(ctx context.Context, started, waitFor chan struct{}) error {
	if started == nil {
		return nil
	}
	close(started)
	select {
	case <-waitFor:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("the other call never started: %w", ctx.Err())
	}
}

// fakeGames answers a query by ids with the asked-for ids that are in matching, and any other
// query with candidates.
type fakeGames struct {
	matching map[int64]bool
	err      error

	candidates      []domain.Game
	attributesError error
	started         chan struct{}
	waitFor         chan struct{}

	queries        []domain.GameQuery
	attributeCalls int
}

func (fake *fakeGames) GetGameAttributes(context.Context) (domain.GameAttributes, error) {
	fake.attributeCalls++
	return domain.GameAttributes{
		Categories: []string{"Economic", "Party"},
		Mechanics:  []string{"Cooperative", "Deck Building"},
	}, fake.attributesError
}

func (fake *fakeGames) GetGames(ctx context.Context, query domain.GameQuery) ([]domain.Game, int64, error) {
	fake.queries = append(fake.queries, query)
	if err := meet(ctx, fake.started, fake.waitFor); err != nil {
		return nil, 0, err
	}
	if fake.err != nil {
		return nil, 0, fake.err
	}
	if query.IDs == nil {
		return fake.candidates, int64(len(fake.candidates)), nil
	}
	var games []domain.Game
	for _, id := range query.IDs {
		if fake.matching[id] {
			games = append(games, domain.Game{ID: id, Name: fmt.Sprintf("game %d", id)})
		}
	}
	return games, int64(len(games)), nil
}

func ownedShelf(gameIDs ...int64) *fakeShelves {
	shelves := &fakeShelves{}
	for _, id := range gameIDs {
		shelves.items = append(shelves.items, domain.ShelfItem{GameID: id, Section: domain.ShelfSectionOwned})
	}
	return shelves
}

func matchingGames(gameIDs ...int64) *fakeGames {
	games := &fakeGames{matching: map[int64]bool{}}
	for _, id := range gameIDs {
		games.matching[id] = true
	}
	return games
}

func newTestService(shelves ShelfSource, games GameSource, pickIndex func(int) int) *Service {
	if pickIndex == nil {
		pickIndex = func(int) int { return 0 }
	}
	service := New(shelves, games, time.Second)
	service.pickIndex = pickIndex
	return service
}

func numberPointer(number int32) *int32 { return &number }

func TestGetRandomGameForTonight_RejectsABadRequest(t *testing.T) {
	tests := []struct {
		name       string
		request    *domain.RandomGameRequest
		wantFields []string
	}{
		{name: "missing user", request: &domain.RandomGameRequest{}, wantFields: []string{"user_id"}},
		{name: "negative user", request: &domain.RandomGameRequest{UserID: -1}, wantFields: []string{"user_id"}},
		{name: "zero players", request: &domain.RandomGameRequest{UserID: 1, PlayersCount: numberPointer(0)}, wantFields: []string{"players_count"}},
		{name: "negative players", request: &domain.RandomGameRequest{UserID: 1, PlayersCount: numberPointer(-2)}, wantFields: []string{"players_count"}},
		{name: "zero minutes", request: &domain.RandomGameRequest{UserID: 1, PlayingTimeMax: numberPointer(0)}, wantFields: []string{"playing_time_max"}},
		{name: "negative minutes", request: &domain.RandomGameRequest{UserID: 1, PlayingTimeMax: numberPointer(-5)}, wantFields: []string{"playing_time_max"}},
		{
			name:       "every problem at once",
			request:    &domain.RandomGameRequest{PlayersCount: numberPointer(0), PlayingTimeMax: numberPointer(0)},
			wantFields: []string{"user_id", "players_count", "playing_time_max"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shelves, games := ownedShelf(1), matchingGames(1)

			game, err := newTestService(shelves, games, nil).GetRandomGameForTonight(context.Background(), tt.request)

			if status.Code(err) != codes.InvalidArgument || game != nil {
				t.Fatalf("got (%v, %v), want InvalidArgument and no game", game, err)
			}
			var fields []string
			for _, detail := range status.Convert(err).Details() {
				if badRequest, ok := detail.(*errdetails.BadRequest); ok {
					for _, violation := range badRequest.GetFieldViolations() {
						fields = append(fields, violation.GetField())
					}
				}
			}
			if !reflect.DeepEqual(fields, tt.wantFields) {
				t.Errorf("violated fields = %v, want %v", fields, tt.wantFields)
			}
			if shelves.calls != 0 || len(games.queries) != 0 {
				t.Error("a bad request reached the other services")
			}
		})
	}
}

func TestGetRandomGameForTonight_RejectsAMissingRequest(t *testing.T) {
	_, err := newTestService(ownedShelf(1), matchingGames(1), nil).GetRandomGameForTonight(context.Background(), nil)

	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("err = %v, want InvalidArgument", err)
	}
}

func TestGetRandomGameForTonight_AsksForTheOwnedGamesThatMeetTheConditions(t *testing.T) {
	shelves, games := ownedShelf(9, 2, 5), matchingGames(2)
	request := &domain.RandomGameRequest{UserID: 42, PlayersCount: numberPointer(4), PlayingTimeMax: numberPointer(60)}

	if _, err := newTestService(shelves, games, nil).GetRandomGameForTonight(context.Background(), request); err != nil {
		t.Fatalf("GetRandomGameForTonight: %v", err)
	}

	if shelves.gotUserID != 42 || shelves.gotSection != domain.ShelfSectionOwned {
		t.Errorf("shelf of user %d, section %q, want user 42 and the owned section", shelves.gotUserID, shelves.gotSection)
	}
	want := []domain.GameQuery{{
		IDs: []int64{2, 5, 9}, Types: []string{"boardgame"}, MinPlayers: 4, MaxPlayers: 4, PlayingTimeMax: 60, Limit: 3,
	}}
	if !reflect.DeepEqual(games.queries, want) {
		t.Errorf("queries = %+v, want %+v", games.queries, want)
	}
}

func TestGetRandomGameForTonight_NoConditionsSendsNone(t *testing.T) {
	games := matchingGames(1)

	if _, err := newTestService(ownedShelf(1), games, nil).GetRandomGameForTonight(context.Background(), &domain.RandomGameRequest{UserID: 1}); err != nil {
		t.Fatalf("GetRandomGameForTonight: %v", err)
	}

	want := []domain.GameQuery{{IDs: []int64{1}, Types: []string{"boardgame"}, Limit: 1}}
	if !reflect.DeepEqual(games.queries, want) {
		t.Errorf("queries = %+v, want %+v", games.queries, want)
	}
}

func TestGetRandomGameForTonight_AsksInBatchesOfAtMost500Ids(t *testing.T) {
	var ids []int64
	for id := int64(1); id <= 1201; id++ {
		ids = append(ids, id)
	}
	games := matchingGames(3, 700, 1201)
	var poolSize int

	_, err := newTestService(ownedShelf(ids...), games, func(count int) int { poolSize = count; return 0 }).
		GetRandomGameForTonight(context.Background(), &domain.RandomGameRequest{UserID: 1})

	if err != nil {
		t.Fatalf("GetRandomGameForTonight: %v", err)
	}
	var sizes, limits []int
	for _, query := range games.queries {
		sizes = append(sizes, len(query.IDs))
		limits = append(limits, int(query.Limit))
	}
	if !reflect.DeepEqual(sizes, []int{500, 500, 201}) || !reflect.DeepEqual(limits, sizes) {
		t.Errorf("batch sizes %v with limits %v, want [500 500 201] for both", sizes, limits)
	}
	if poolSize != 3 {
		t.Errorf("drawn from %d games, want the 3 matching games of all batches", poolSize)
	}
}

func TestGetRandomGameForTonight_ARepeatedShelfEntryDoesNotRaiseItsChance(t *testing.T) {
	// the shelf is read page by page, so a change between two pages can repeat an entry
	var poolSize int

	_, err := newTestService(ownedShelf(7, 8, 7), matchingGames(7, 8), func(count int) int { poolSize = count; return 0 }).
		GetRandomGameForTonight(context.Background(), &domain.RandomGameRequest{UserID: 1})

	if err != nil || poolSize != 2 {
		t.Errorf("drawn from %d games (err %v), want 2", poolSize, err)
	}
}

func TestGetRandomGameForTonight_ReturnsTheDrawnGame(t *testing.T) {
	for index, wantID := range []int64{1, 2, 3} {
		game, err := newTestService(ownedShelf(1, 2, 3), matchingGames(1, 2, 3), func(int) int { return index }).
			GetRandomGameForTonight(context.Background(), &domain.RandomGameRequest{UserID: 1})

		if err != nil || game.ID != wantID {
			t.Errorf("index %d: got (%+v, %v), want game %d", index, game, err, wantID)
		}
	}
}

func TestGetRandomGameForTonight_EveryMatchingGameHasTheSameChance(t *testing.T) {
	seeded := rand.New(rand.NewPCG(1, 2)) // fixed seed: the same draws on every run
	service := newTestService(ownedShelf(1, 2, 3, 4), matchingGames(1, 2, 3), seeded.IntN)
	drawn := map[int64]int{}

	for range 3000 {
		game, err := service.GetRandomGameForTonight(context.Background(), &domain.RandomGameRequest{UserID: 1})
		if err != nil {
			t.Fatalf("GetRandomGameForTonight: %v", err)
		}
		drawn[game.ID]++
	}

	for _, id := range []int64{1, 2, 3} {
		if drawn[id] < 900 || drawn[id] > 1100 {
			t.Errorf("game %d was drawn %d of 3000 times, want about 1000 (%v)", id, drawn[id], drawn)
		}
	}
	if drawn[4] != 0 {
		t.Errorf("a game that does not match was drawn %d times", drawn[4])
	}
}

func TestGetRandomGameForTonight_NothingToDrawFrom(t *testing.T) {
	tests := []struct {
		name         string
		shelves      *fakeShelves
		request      *domain.RandomGameRequest
		wantReason   string
		wantMessage  []string
		wantMetadata map[string]string
	}{
		{
			name:         "no owned games",
			shelves:      ownedShelf(),
			request:      &domain.RandomGameRequest{UserID: 1},
			wantReason:   "NO_OWNED_GAMES",
			wantMessage:  []string{"no owned games"},
			wantMetadata: map[string]string{},
		},
		{
			name:         "owned games, none matches the conditions",
			shelves:      ownedShelf(1, 2),
			request:      &domain.RandomGameRequest{UserID: 1, PlayersCount: numberPointer(6), PlayingTimeMax: numberPointer(20)},
			wantReason:   "NO_MATCHING_GAMES",
			wantMessage:  []string{"2 owned games meets the conditions: 6 players, at most 20 minutes"},
			wantMetadata: map[string]string{"owned_games": "2", "players_count": "6", "playing_time_max": "20"},
		},
		{
			name:         "owned games, none is a base game",
			shelves:      ownedShelf(1),
			request:      &domain.RandomGameRequest{UserID: 1},
			wantReason:   "NO_MATCHING_GAMES",
			wantMessage:  []string{"1 owned game"},
			wantMetadata: map[string]string{"owned_games": "1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			games := matchingGames()

			game, err := newTestService(tt.shelves, games, nil).GetRandomGameForTonight(context.Background(), tt.request)

			if status.Code(err) != codes.NotFound || game != nil {
				t.Fatalf("got (%v, %v), want NotFound and no game", game, err)
			}
			for _, fragment := range tt.wantMessage {
				if !strings.Contains(status.Convert(err).Message(), fragment) {
					t.Errorf("message %q does not contain %q", status.Convert(err).Message(), fragment)
				}
			}
			var info *errdetails.ErrorInfo
			for _, detail := range status.Convert(err).Details() {
				if errorInfo, ok := detail.(*errdetails.ErrorInfo); ok {
					info = errorInfo
				}
			}
			if info == nil || info.GetReason() != tt.wantReason || info.GetDomain() != "recommendgame" {
				t.Fatalf("details = %v, want reason %s of recommendgame", info, tt.wantReason)
			}
			if got := info.GetMetadata(); len(got) != len(tt.wantMetadata) || (len(got) > 0 && !reflect.DeepEqual(got, tt.wantMetadata)) {
				t.Errorf("metadata = %v, want %v", got, tt.wantMetadata)
			}
			if tt.wantReason == "NO_OWNED_GAMES" && len(games.queries) != 0 {
				t.Error("the catalog was asked although there is nothing to ask about")
			}
		})
	}
}

func TestGetRandomGameForTonight_FailuresOfTheOtherServices(t *testing.T) {
	tests := []struct {
		name       string
		shelfError error
		gamesError error
		wantCode   codes.Code
	}{
		{name: "unknown user", shelfError: fmt.Errorf("%w: id 1", domain.ErrUserNotFound), wantCode: codes.NotFound},
		{name: "users service down", shelfError: fmt.Errorf("%w: dial tcp 10.0.0.1", domain.ErrUsersUnavailable), wantCode: codes.Unavailable},
		{name: "catalog down", gamesError: fmt.Errorf("%w: dial tcp 10.0.0.2", domain.ErrCatalogUnavailable), wantCode: codes.Unavailable},
		{name: "unexpected answer of users", shelfError: errors.New("secret detail"), wantCode: codes.Internal},
		{name: "unexpected answer of the catalog", gamesError: status.Error(codes.InvalidArgument, "secret detail"), wantCode: codes.Internal},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shelves, games := ownedShelf(1), matchingGames(1)
			shelves.err, games.err = tt.shelfError, tt.gamesError

			_, err := newTestService(shelves, games, nil).GetRandomGameForTonight(context.Background(), &domain.RandomGameRequest{UserID: 1})

			if got := status.Code(err); got != tt.wantCode {
				t.Fatalf("code = %v, want %v (err %v)", got, tt.wantCode, err)
			}
			clientMessage := status.Convert(err).Message()
			if strings.Contains(clientMessage, "10.0.0") || strings.Contains(clientMessage, "secret") {
				t.Errorf("the client message %q leaks the cause", clientMessage)
			}
			cause := tt.shelfError
			if cause == nil {
				cause = tt.gamesError
			}
			if !errors.Is(err, cause) {
				t.Errorf("err = %v, want the cause kept for the logs", err)
			}
		})
	}
}

func TestGetRandomGameForTonight_HasATimeBudget(t *testing.T) {
	shelves := &fakeShelves{block: true}
	service := New(shelves, matchingGames(), 50*time.Millisecond)
	started := time.Now()

	_, err := service.GetRandomGameForTonight(context.Background(), &domain.RandomGameRequest{UserID: 1})

	if got := status.Code(err); got != codes.DeadlineExceeded {
		t.Errorf("code = %v, want DeadlineExceeded (err %v)", got, err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Errorf("took %v, want about the 50ms budget", elapsed)
	}
}
