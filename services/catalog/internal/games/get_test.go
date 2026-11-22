package games

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/repository"
)

func TestService_GetGame(t *testing.T) {
	tests := []struct {
		name      string
		id        domain.GameID
		game      *domain.Game
		repoErr   error
		wantCode  codes.Code
		wantCalls int
	}{
		{name: "success", id: 1, game: &domain.Game{ID: 1, Name: "Catan"}, wantCode: codes.OK, wantCalls: 1},
		{name: "zero id", id: 0, wantCode: codes.InvalidArgument},
		{name: "negative id", id: -1, wantCode: codes.InvalidArgument},
		{name: "not found", id: 1, repoErr: fmt.Errorf("game 1: %w", repository.ErrNotFound), wantCode: codes.NotFound, wantCalls: 1},
		{name: "repository error", id: 1, repoErr: errors.New("boom"), wantCode: codes.Internal, wantCalls: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepository{
				getGameFn: func(context.Context, domain.GameID) (*domain.Game, error) { return tt.game, tt.repoErr },
			}

			resp, err := newTestService(repo).GetGame(context.Background(), tt.id)

			if got := codeOf(err); got != tt.wantCode {
				t.Fatalf("code = %v, want %v (err=%v)", got, tt.wantCode, err)
			}
			if got := repo.calls["GetGame"]; got != tt.wantCalls {
				t.Errorf("repository GetGame calls = %d, want %d", got, tt.wantCalls)
			}
			if tt.wantCode != codes.OK {
				if resp != nil {
					t.Errorf("resp = %+v, want nil on error", resp)
				}
				return
			}
			if resp == nil || resp.Game != tt.game {
				t.Errorf("resp = %+v, want game %+v", resp, tt.game)
			}
		})
	}
}

func TestService_GetGames(t *testing.T) {
	games := []*domain.Game{{ID: 1, Name: "A"}, {ID: 2, Name: "B"}}

	tests := []struct {
		name     string
		games    []*domain.Game
		total    int64 // number of all matches, independent of the page size
		repoErr  error
		wantCode codes.Code
	}{
		{name: "success", games: games, total: 40, wantCode: codes.OK},
		{name: "empty result is ok", games: []*domain.Game{}, total: 0, wantCode: codes.OK},
		{name: "not found", repoErr: repository.ErrNotFound, wantCode: codes.NotFound},
		{name: "repository error", repoErr: errors.New("boom"), wantCode: codes.Internal},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepository{
				getGamesFn: func(context.Context, *repository.GameFilters) ([]*domain.Game, error) {
					return tt.games, tt.repoErr
				},
				countGamesFn: func(context.Context, *repository.GameFilters) (int64, error) { return tt.total, nil },
			}

			resp, err := newTestService(repo).GetGames(context.Background(), &domain.GetGamesRequest{})

			if got := codeOf(err); got != tt.wantCode {
				t.Fatalf("code = %v, want %v (err=%v)", got, tt.wantCode, err)
			}
			if tt.wantCode != codes.OK {
				if resp != nil {
					t.Errorf("resp = %+v, want nil on error", resp)
				}
				return
			}
			if resp.Total != tt.total {
				t.Errorf("Total = %d, want %d", resp.Total, tt.total)
			}
			if !reflect.DeepEqual(resp.Games, tt.games) {
				t.Errorf("Games = %+v, want %+v", resp.Games, tt.games)
			}
		})
	}
}

func Test_prepareGameFilters(t *testing.T) {
	req := &domain.GetGamesRequest{
		NameContains:      "cat",
		Types:             []string{"boardgame"},
		MinPlayers:        2,
		MaxPlayers:        4,
		PlayingTimeMax:    90,
		MinAge:            10,
		Mechanics:         []string{"Dice Rolling"},
		Categories:        []string{"Strategy"},
		MinBayesAverage:   6.5,
		MinUsersRated:     100,
		ExcludeExpansions: []int64{1, 2},
		SortBy:            domain.SortByRank,
		SortOrder:         domain.SortOrderDesc,
		Limit:             20,
		Offset:            40,
	}
	want := &repository.GameFilters{
		NameContains:      "cat",
		Types:             []string{"boardgame"},
		MinPlayers:        2,
		MaxPlayers:        4,
		PlayingTimeMax:    90,
		MinAge:            10,
		Mechanics:         []string{"Dice Rolling"},
		Categories:        []string{"Strategy"},
		MinBayesAverage:   6.5,
		MinUsersRated:     100,
		ExcludeExpansions: []int64{1, 2},
		SortBy:            domain.SortByRank,
		SortOrder:         domain.SortOrderDesc,
		Limit:             20,
		Offset:            40,
	}

	if got := prepareGameFilters(req); !reflect.DeepEqual(got, want) {
		t.Errorf("prepareGameFilters() = %+v, want %+v", got, want)
	}
}

func TestService_GetGames_PassesFiltersToRepository(t *testing.T) {
	repo := &fakeRepository{
		getGamesFn:   func(context.Context, *repository.GameFilters) ([]*domain.Game, error) { return nil, nil },
		countGamesFn: func(context.Context, *repository.GameFilters) (int64, error) { return 0, nil },
	}

	_, err := newTestService(repo).GetGames(context.Background(), &domain.GetGamesRequest{NameContains: "x", Limit: 3})
	if err != nil {
		t.Fatal(err)
	}
	if repo.gotFilters == nil || repo.gotFilters.NameContains != "x" || repo.gotFilters.Limit != 3 {
		t.Errorf("repository got filters %+v", repo.gotFilters)
	}
}

func TestService_GetGames_TotalIsNumberOfAllMatches(t *testing.T) {
	page := []*domain.Game{{ID: 5, Name: "E"}, {ID: 6, Name: "F"}}
	repo := &fakeRepository{
		getGamesFn:   func(context.Context, *repository.GameFilters) ([]*domain.Game, error) { return page, nil },
		countGamesFn: func(context.Context, *repository.GameFilters) (int64, error) { return 7, nil },
	}
	req := &domain.GetGamesRequest{NameContains: "cat", Limit: 2, Offset: 4}

	resp, err := newTestService(repo).GetGames(context.Background(), req)
	if err != nil {
		t.Fatalf("GetGames() error = %v", err)
	}

	if resp.Total != 7 {
		t.Errorf("Total = %d, want 7 (all matches, not the %d games on this page)", resp.Total, len(page))
	}
	if !reflect.DeepEqual(resp.Games, page) {
		t.Errorf("Games = %+v, want %+v", resp.Games, page)
	}
	if repo.gotCount == nil || repo.gotCount.NameContains != "cat" {
		t.Errorf("count was asked with filters %+v, want the request's filters", repo.gotCount)
	}
}

func TestService_GetGames_CountFailure(t *testing.T) {
	tests := []struct {
		name  string
		cause error
		code  codes.Code
	}{
		{name: "storage error", cause: errors.New(`ERROR: relation "games" does not exist (SQLSTATE 42P01)`), code: codes.Internal},
		{name: "deadline exceeded", cause: fmt.Errorf("count games: %w", context.DeadlineExceeded), code: codes.DeadlineExceeded},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepository{
				getGamesFn: func(context.Context, *repository.GameFilters) ([]*domain.Game, error) {
					return []*domain.Game{{ID: 1}}, nil
				},
				countGamesFn: func(context.Context, *repository.GameFilters) (int64, error) { return 0, tt.cause },
			}

			resp, err := newTestService(repo).GetGames(context.Background(), &domain.GetGamesRequest{})

			if got := codeOf(err); got != tt.code {
				t.Fatalf("code = %v, want %v (err=%v)", got, tt.code, err)
			}
			if resp != nil {
				t.Errorf("resp = %+v, want nil when counting fails", resp)
			}
			if msg := status.Convert(err).Message(); strings.Contains(msg, "SQLSTATE") {
				t.Errorf("client message %q leaks storage details", msg)
			}
		})
	}
}
