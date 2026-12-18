package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
)

func candidates(count int) []domain.Game {
	var games []domain.Game
	for id := 1; id <= count; id++ {
		// the lower the id, the better the rating
		games = append(games, domain.Game{ID: int64(id), Stats: domain.GameStats{BayesAverage: 9 - float64(id)/100}})
	}
	return games
}

func recommendedIDs(games []domain.Game) []int64 {
	ids := []int64{}
	for _, game := range games {
		ids = append(ids, game.ID)
	}
	return ids
}

func violatedFields(err error) []string {
	var fields []string
	for _, detail := range status.Convert(err).Details() {
		if badRequest, ok := detail.(*errdetails.BadRequest); ok {
			for _, violation := range badRequest.GetFieldViolations() {
				fields = append(fields, violation.GetField())
			}
		}
	}
	return fields
}

func averagePointer(average float64) *float64 { return &average }

func TestGetRecommendation_RejectsABadRequest(t *testing.T) {
	tests := []struct {
		name       string
		request    *domain.RecommendationRequest
		wantFields []string
	}{
		{name: "missing request", request: nil, wantFields: []string{"request"}},
		{name: "missing user", request: &domain.RecommendationRequest{}, wantFields: []string{"user_id"}},
		{name: "zero players", request: &domain.RecommendationRequest{UserID: 1, PlayersCount: numberPointer(0)}, wantFields: []string{"criteria.players_count"}},
		{name: "zero minutes", request: &domain.RecommendationRequest{UserID: 1, PlayingTimeMax: numberPointer(0)}, wantFields: []string{"criteria.playing_time_max"}},
		{name: "zero age", request: &domain.RecommendationRequest{UserID: 1, MinAge: numberPointer(0)}, wantFields: []string{"criteria.min_age"}},
		{name: "negative average", request: &domain.RecommendationRequest{UserID: 1, MinBayesAverage: averagePointer(-0.1)}, wantFields: []string{"criteria.min_bayes_average"}},
		{name: "average above 10", request: &domain.RecommendationRequest{UserID: 1, MinBayesAverage: averagePointer(10.1)}, wantFields: []string{"criteria.min_bayes_average"}},
		{name: "average that is not a number", request: &domain.RecommendationRequest{UserID: 1, MinBayesAverage: averagePointer(math.NaN())}, wantFields: []string{"criteria.min_bayes_average"}},
		{name: "unknown mechanic", request: &domain.RecommendationRequest{UserID: 1, Mechanics: []string{"deck building"}}, wantFields: []string{"criteria.mechanics"}},
		{name: "empty category", request: &domain.RecommendationRequest{UserID: 1, Categories: []string{""}}, wantFields: []string{"criteria.categories"}},
		{
			name:       "every problem at once",
			request:    &domain.RecommendationRequest{PlayersCount: numberPointer(0), Mechanics: []string{"Flying"}, Categories: []string{"Nope"}},
			wantFields: []string{"user_id", "criteria.players_count", "criteria.mechanics", "criteria.categories"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shelves, games := ownedShelf(), &fakeGames{candidates: candidates(3)}

			got, err := newTestService(shelves, games, nil).GetRecommendation(context.Background(), tt.request)

			if status.Code(err) != codes.InvalidArgument || got != nil {
				t.Fatalf("got (%v, %v), want InvalidArgument and no games", got, err)
			}
			if fields := violatedFields(err); !reflect.DeepEqual(fields, tt.wantFields) {
				t.Errorf("violated fields = %v, want %v", fields, tt.wantFields)
			}
			if shelves.calls != 0 || len(games.queries) != 0 {
				t.Error("a bad request reached the shelf or the games")
			}
		})
	}
}

func TestGetRecommendation_NamesTheUnknownPreferences(t *testing.T) {
	_, err := newTestService(ownedShelf(), &fakeGames{}, nil).GetRecommendation(context.Background(),
		&domain.RecommendationRequest{UserID: 1, Mechanics: []string{"Deck Building", "Flying", "Swimming"}})

	message := status.Convert(err).Message()
	if !strings.Contains(message, `"Flying", "Swimming"`) || strings.Contains(message, `"Deck Building"`) {
		t.Errorf("message = %q, want only the unknown values named", message)
	}
}

func TestGetRecommendation_ReadsTheAllowedValuesOnlyForPreferences(t *testing.T) {
	games := &fakeGames{}

	if _, err := newTestService(ownedShelf(), games, nil).GetRecommendation(context.Background(), &domain.RecommendationRequest{UserID: 1}); err != nil {
		t.Fatalf("GetRecommendation: %v", err)
	}

	if games.attributeCalls != 0 {
		t.Errorf("the allowed values were read %d times, want 0", games.attributeCalls)
	}
}

func TestGetRecommendation_AsksForTheBestRatedGamesThatMeetTheConditions(t *testing.T) {
	shelves, games := ownedShelf(), &fakeGames{}
	request := &domain.RecommendationRequest{
		UserID: 42, PlayersCount: numberPointer(4), PlayingTimeMax: numberPointer(60), MinAge: numberPointer(10),
		MinBayesAverage: averagePointer(7), Mechanics: []string{"Deck Building"}, Categories: []string{"Economic"},
	}

	if _, err := newTestService(shelves, games, nil).GetRecommendation(context.Background(), request); err != nil {
		t.Fatalf("GetRecommendation: %v", err)
	}

	if shelves.gotUserID != 42 || shelves.gotSection != domain.ShelfSectionAll {
		t.Errorf("shelf of user %d, section %q, want user 42 and the whole shelf", shelves.gotUserID, shelves.gotSection)
	}
	// the preferences are not conditions, so the query does not carry them
	want := []domain.GameQuery{{
		Types: []string{"boardgame"}, MinPlayers: 4, MaxPlayers: 4, PlayingTimeMax: 60, MinAge: 10, MinBayesAverage: 7,
		Sort: domain.GameSortBestRated, Limit: 250,
	}}
	if !reflect.DeepEqual(games.queries, want) {
		t.Errorf("queries = %+v, want %+v", games.queries, want)
	}
}

func TestGetRecommendation_LeavesOutTheGamesOnTheShelfAndKeepsTheBestTen(t *testing.T) {
	shelves := &fakeShelves{items: []domain.ShelfItem{
		{GameID: 1, Section: domain.ShelfSectionOwned},
		{GameID: 3, Section: domain.ShelfSectionWishlist},
	}}

	got, err := newTestService(shelves, &fakeGames{candidates: candidates(20)}, nil).
		GetRecommendation(context.Background(), &domain.RecommendationRequest{UserID: 1})

	want := []int64{2, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	if err != nil || !reflect.DeepEqual(recommendedIDs(got), want) {
		t.Errorf("got (%v, %v), want %v", recommendedIDs(got), err, want)
	}
}

func TestGetRecommendation_OrdersByThePreferences(t *testing.T) {
	games := &fakeGames{candidates: []domain.Game{
		{ID: 1, Stats: domain.GameStats{BayesAverage: 8}},
		{ID: 2, Mechanics: []string{"Deck Building"}, Stats: domain.GameStats{BayesAverage: 7}},
	}}

	got, err := newTestService(ownedShelf(), games, nil).GetRecommendation(context.Background(),
		&domain.RecommendationRequest{UserID: 1, Mechanics: []string{"Deck Building"}})

	if err != nil || !reflect.DeepEqual(recommendedIDs(got), []int64{2, 1}) {
		t.Errorf("got (%v, %v), want [2 1]", recommendedIDs(got), err)
	}
}

func TestGetRecommendation_NothingToRecommendIsNotAnError(t *testing.T) {
	got, err := newTestService(ownedShelf(1), &fakeGames{candidates: candidates(1)}, nil).
		GetRecommendation(context.Background(), &domain.RecommendationRequest{UserID: 1})

	if err != nil || len(got) != 0 {
		t.Errorf("got (%v, %v), want no games and no error", got, err)
	}
}

func TestGetRecommendation_AsksForTheShelfAndTheGamesAtTheSameTime(t *testing.T) {
	shelfStarted, gamesStarted := make(chan struct{}), make(chan struct{})
	shelves := &fakeShelves{started: shelfStarted, waitFor: gamesStarted}
	games := &fakeGames{started: gamesStarted, waitFor: shelfStarted}

	// each call waits for the other one to start: one after the other they would run out of time
	_, err := New(shelves, games, time.Second).GetRecommendation(context.Background(), &domain.RecommendationRequest{UserID: 1})

	if err != nil {
		t.Errorf("GetRecommendation: %v", err)
	}
}

func TestGetRecommendation_FailuresOfTheOtherServices(t *testing.T) {
	tests := []struct {
		name            string
		shelfError      error
		gamesError      error
		attributesError error
		wantCode        codes.Code
	}{
		{name: "unknown user", shelfError: fmt.Errorf("%w: id 1", domain.ErrUserNotFound), wantCode: codes.NotFound},
		{name: "users service down", shelfError: fmt.Errorf("%w: x", domain.ErrUsersUnavailable), wantCode: codes.Unavailable},
		{name: "catalog down", gamesError: fmt.Errorf("%w: x", domain.ErrCatalogUnavailable), wantCode: codes.Unavailable},
		{name: "catalog down while checking the preferences", attributesError: fmt.Errorf("%w: x", domain.ErrCatalogUnavailable), wantCode: codes.Unavailable},
		{name: "unexpected answer", gamesError: errors.New("secret detail"), wantCode: codes.Internal},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shelves := &fakeShelves{err: tt.shelfError}
			games := &fakeGames{err: tt.gamesError, attributesError: tt.attributesError}

			got, err := newTestService(shelves, games, nil).GetRecommendation(context.Background(),
				&domain.RecommendationRequest{UserID: 1, Categories: []string{"Party"}})

			if status.Code(err) != tt.wantCode || got != nil {
				t.Errorf("got (%v, %v), want code %v and no games", got, err, tt.wantCode)
			}
		})
	}
}

func TestGetRecommendation_ABadRequestIsReportedEvenWhenTheCatalogIsDown(t *testing.T) {
	games := &fakeGames{attributesError: domain.ErrCatalogUnavailable}

	_, err := newTestService(ownedShelf(), games, nil).GetRecommendation(context.Background(),
		&domain.RecommendationRequest{UserID: -1, Categories: []string{"Party"}})

	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("err = %v, want InvalidArgument", err)
	}
}

func TestGetRecommendation_HasATimeBudget(t *testing.T) {
	_, err := New(&fakeShelves{block: true}, &fakeGames{}, 50*time.Millisecond).
		GetRecommendation(context.Background(), &domain.RecommendationRequest{UserID: 1})

	if status.Code(err) != codes.DeadlineExceeded {
		t.Errorf("err = %v, want DeadlineExceeded", err)
	}
}
