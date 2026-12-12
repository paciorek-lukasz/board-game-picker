//go:build integration

package service_test

// These tests run the service with its real clients against a running catalog and users with
// the sample data (`make start` in the repository root):
//
//	CGO_ENABLED=0 go test -tags integration ./internal/service/...
//
// The addresses come from RECOMMEND_IT_CATALOG_ADDR and RECOMMEND_IT_USERS_ADDR (default
// localhost:50051 and localhost:50052). Facts about the sample data used below: user 13 has 70
// owned games and 22 rated 7 or more; user 9 has an empty shelf.

import (
	"context"
	"log/slog"
	"os"
	"slices"
	"testing"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/catalogclient"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/resilience"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/service"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/usersclient"
)

const (
	userWithBigShelf = 13
	userWithoutGames = 9
)

type realServices struct {
	service *service.Service
	catalog *catalogclient.Client
	users   *usersclient.Client
}

func addressFromEnvironment(variable, fallback string) string {
	if address := os.Getenv(variable); address != "" {
		return address
	}
	return fallback
}

func startRealServices(t *testing.T) realServices {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	breaker := resilience.BreakerSettings{MinRequests: 5, FailureRatio: 0.6, Window: 30 * time.Second, OpenTimeout: 30 * time.Second}

	catalog, err := catalogclient.New(catalogclient.Settings{
		Address: addressFromEnvironment("RECOMMEND_IT_CATALOG_ADDR", "localhost:50051"), Timeout: 2 * time.Second, Breaker: breaker,
	}, logger)
	if err != nil {
		t.Fatalf("catalog client: %v", err)
	}
	t.Cleanup(func() { catalog.Close() })
	users, err := usersclient.New(usersclient.Settings{
		Address: addressFromEnvironment("RECOMMEND_IT_USERS_ADDR", "localhost:50052"), Timeout: 2 * time.Second, Breaker: breaker,
	}, logger)
	if err != nil {
		t.Fatalf("users client: %v", err)
	}
	t.Cleanup(func() { users.Close() })

	// the first request reads the whole catalog into the index, which takes a while
	return realServices{service: service.New(users, catalog, 10*time.Second), catalog: catalog, users: users}
}

func idsOf(games []domain.Game) []int64 {
	ids := make([]int64, 0, len(games))
	for _, game := range games {
		ids = append(ids, game.ID)
	}
	return ids
}

func (real realServices) shelfOf(t *testing.T, userID int64) map[int64]domain.ShelfItem {
	t.Helper()
	items, err := real.users.GetShelf(context.Background(), userID, domain.ShelfSectionAll)
	if err != nil {
		t.Fatalf("shelf of user %d (is `make start` running?): %v", userID, err)
	}
	shelf := make(map[int64]domain.ShelfItem, len(items))
	for _, item := range items {
		shelf[item.GameID] = item
	}
	return shelf
}

func (real realServices) gamesByID(t *testing.T, gameIDs []int64) []domain.Game {
	t.Helper()
	games, _, err := real.catalog.GetGames(context.Background(), domain.GameQuery{IDs: gameIDs, Limit: int32(len(gameIDs))})
	if err != nil {
		t.Fatalf("games %v: %v", gameIDs, err)
	}
	return games
}

func sharesACategory(first, second domain.Game) bool {
	return slices.ContainsFunc(first.Categories, func(category string) bool { return slices.Contains(second.Categories, category) })
}

func TestGetRandomGameForTonight_PicksAnOwnedGame(t *testing.T) {
	real := startRealServices(t)
	shelf := real.shelfOf(t, userWithBigShelf)

	got, err := real.service.GetRandomGameForTonight(context.Background(), &domain.RandomGameRequest{UserID: userWithBigShelf})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if item, onShelf := shelf[got.ID]; !onShelf || item.Section != domain.ShelfSectionOwned {
		t.Errorf("game %d is not an owned game of user %d: %+v", got.ID, userWithBigShelf, item)
	}
}

func TestGetRandomGameForTonight_AUserWithoutGames(t *testing.T) {
	real := startRealServices(t)

	_, err := real.service.GetRandomGameForTonight(context.Background(), &domain.RandomGameRequest{UserID: userWithoutGames})

	if status.Code(err) != codes.NotFound {
		t.Errorf("err = %v, want NotFound", err)
	}
}

func TestGetSimilarGames_AreOtherGamesOfTheSameCategory(t *testing.T) {
	real := startRealServices(t)
	const baseGameID = 7777
	base := real.gamesByID(t, []int64{baseGameID})[0]

	got, err := real.service.GetSimilarGames(context.Background(), baseGameID)

	if err != nil || len(got) != 10 {
		t.Fatalf("got %d games and error %v, want 10 games", len(got), err)
	}
	for _, game := range got {
		if game.ID == baseGameID || !sharesACategory(game, base) || game.Type != domain.GameTypeBoardGame {
			t.Errorf("game %d (%s, %v) is not a base game like game %d (%v)", game.ID, game.Type, game.Categories, baseGameID, base.Categories)
		}
	}
}

func TestGetBasedOnRatings_RecommendsGamesLikeTheLikedOnesAndNotOnTheShelf(t *testing.T) {
	real := startRealServices(t)
	shelf := real.shelfOf(t, userWithBigShelf)
	var likedIDs []int64
	for gameID, item := range shelf {
		if item.Rating >= 7 {
			likedIDs = append(likedIDs, gameID)
		}
	}
	liked := real.gamesByID(t, likedIDs)

	got, err := real.service.GetBasedOnRatings(context.Background(), &domain.BasedOnRatingsRequest{UserID: userWithBigShelf})

	if err != nil || len(got) != 10 {
		t.Fatalf("got %d games and error %v, want 10 games", len(got), err)
	}
	if len(liked) != 22 {
		t.Errorf("user %d has %d liked games, the sample data has 22", userWithBigShelf, len(liked))
	}
	for _, game := range got {
		if _, onShelf := shelf[game.ID]; onShelf {
			t.Errorf("game %d is on the shelf", game.ID)
		}
		if !slices.ContainsFunc(liked, func(likedGame domain.Game) bool { return sharesACategory(game, likedGame) }) {
			t.Errorf("game %d (%v) shares no category with a liked game", game.ID, game.Categories)
		}
	}
}

func TestGetBasedOnRatings_AUserWithoutRatingsNeedsMore(t *testing.T) {
	real := startRealServices(t)

	_, err := real.service.GetBasedOnRatings(context.Background(), &domain.BasedOnRatingsRequest{UserID: userWithoutGames})

	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("err = %v, want FailedPrecondition", err)
	}
	var reason string
	for _, detail := range status.Convert(err).Details() {
		if info, isInfo := detail.(*errdetails.ErrorInfo); isInfo {
			reason = info.Reason
		}
	}
	if reason != "NOT_ENOUGH_RATINGS" {
		t.Errorf("reason = %q, want NOT_ENOUGH_RATINGS", reason)
	}
}

func TestGetRecommendation_GamesForFourPlayersNotOnTheShelf(t *testing.T) {
	real := startRealServices(t)
	shelf := real.shelfOf(t, userWithBigShelf)
	players := int32(4)

	got, err := real.service.GetRecommendation(context.Background(), &domain.RecommendationRequest{UserID: userWithBigShelf, PlayersCount: &players})

	if err != nil || len(got) == 0 {
		t.Fatalf("got %d games and error %v, want some games", len(got), err)
	}
	for _, game := range got {
		if _, onShelf := shelf[game.ID]; onShelf {
			t.Errorf("game %d is on the shelf", game.ID)
		}
		if game.MinPlayers > players || game.MaxPlayers < players {
			t.Errorf("game %d is for %d-%d players, not for %d", game.ID, game.MinPlayers, game.MaxPlayers, players)
		}
	}
}
