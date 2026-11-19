package games

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"google.golang.org/grpc/codes"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/repository"
)

func storedGame() *domain.Game {
	return &domain.Game{
		ID:            9,
		Type:          "boardgame",
		Name:          "Catan",
		Description:   "old description",
		YearPublished: 1995,
		MinPlayers:    3,
		MaxPlayers:    4,
		PlayingTime:   90,
		MinPlayTime:   60,
		MaxPlayTime:   120,
		MinAge:        10,
		Mechanics:     []string{"Trading"},
		Categories:    []string{"Negotiation"},
		Expansions:    []string{"Seafarers"},
		Stats:         domain.Stats{UsersRated: 100, Average: 7.1},
		Subranks:      []domain.Subrank{{Name: "strategic", Value: 5}},
	}
}

func TestService_UpdateGame_Validation(t *testing.T) {
	tests := []struct {
		name string
		req  *domain.UpdateGameRequest
	}{
		{name: "nil request", req: nil},
		{name: "zero id", req: &domain.UpdateGameRequest{ID: 0}},
		{name: "negative id", req: &domain.UpdateGameRequest{ID: -2}},
		{name: "empty name", req: &domain.UpdateGameRequest{ID: 1, Name: ptr("")}},
		{name: "whitespace name", req: &domain.UpdateGameRequest{ID: 1, Name: ptr("  ")}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepository{}

			resp, err := newTestService(repo).UpdateGame(context.Background(), tt.req)

			if got := codeOf(err); got != codes.InvalidArgument {
				t.Fatalf("code = %v, want InvalidArgument (err=%v)", got, err)
			}
			if resp != nil {
				t.Errorf("resp = %+v, want nil", resp)
			}
			if len(repo.calls) != 0 {
				t.Errorf("repository must not be called, got %v", repo.calls)
			}
		})
	}
}

func TestService_UpdateGame_RepositoryErrors(t *testing.T) {
	notFound := fmt.Errorf("game 9: %w", repository.ErrNotFound)
	boom := errors.New("boom")

	tests := []struct {
		name        string
		getErr      error
		updateErr   error
		wantCode    codes.Code
		wantUpdates int
	}{
		{name: "get not found", getErr: notFound, wantCode: codes.NotFound},
		{name: "get internal", getErr: boom, wantCode: codes.Internal},
		{name: "update not found", updateErr: notFound, wantCode: codes.NotFound, wantUpdates: 1},
		{name: "update internal", updateErr: boom, wantCode: codes.Internal, wantUpdates: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepository{
				getGameFn: func(context.Context, domain.GameID) (*domain.Game, error) {
					if tt.getErr != nil {
						return nil, tt.getErr
					}
					return storedGame(), nil
				},
				updateGameFn: func(context.Context, *domain.Game) (*domain.Game, error) {
					return nil, tt.updateErr
				},
			}

			resp, err := newTestService(repo).UpdateGame(context.Background(), &domain.UpdateGameRequest{ID: 9, Name: ptr("New")})

			if got := codeOf(err); got != tt.wantCode {
				t.Fatalf("code = %v, want %v (err=%v)", got, tt.wantCode, err)
			}
			if resp != nil {
				t.Errorf("resp = %+v, want nil", resp)
			}
			if got := repo.calls["UpdateGame"]; got != tt.wantUpdates {
				t.Errorf("UpdateGame calls = %d, want %d", got, tt.wantUpdates)
			}
		})
	}
}

func TestService_UpdateGame_PartialUpdate(t *testing.T) {
	tests := []struct {
		name   string
		req    *domain.UpdateGameRequest
		modify func(g *domain.Game) // changes expected relative to storedGame()
	}{
		{
			name:   "no fields keeps everything",
			req:    &domain.UpdateGameRequest{ID: 9},
			modify: func(*domain.Game) {},
		},
		{
			name:   "name only",
			req:    &domain.UpdateGameRequest{ID: 9, Name: ptr("Catan 2")},
			modify: func(g *domain.Game) { g.Name = "Catan 2" },
		},
		{
			name: "all scalars",
			req: &domain.UpdateGameRequest{
				ID:            9,
				Type:          ptr("boardgameexpansion"),
				Name:          ptr("X"),
				Description:   ptr("new"),
				YearPublished: ptr(int32(2000)),
				MinPlayers:    ptr(int32(1)),
				MaxPlayers:    ptr(int32(6)),
				PlayingTime:   ptr(int32(30)),
				MinPlayTime:   ptr(int32(20)),
				MaxPlayTime:   ptr(int32(40)),
				MinAge:        ptr(int32(8)),
			},
			modify: func(g *domain.Game) {
				g.Type, g.Name, g.Description = "boardgameexpansion", "X", "new"
				g.YearPublished, g.MinPlayers, g.MaxPlayers = 2000, 1, 6
				g.PlayingTime, g.MinPlayTime, g.MaxPlayTime, g.MinAge = 30, 20, 40, 8
			},
		},
		{
			name:   "zero value pointer overrides",
			req:    &domain.UpdateGameRequest{ID: 9, MinAge: ptr(int32(0)), Description: ptr("")},
			modify: func(g *domain.Game) { g.MinAge = 0; g.Description = "" },
		},
		{
			name: "slices replaced when non-empty",
			req: &domain.UpdateGameRequest{
				ID:         9,
				Mechanics:  []string{"Dice Rolling", "Trading"},
				Categories: []string{"Strategy"},
				Expansions: []string{"Cities"},
			},
			modify: func(g *domain.Game) {
				g.Mechanics = []string{"Dice Rolling", "Trading"}
				g.Categories = []string{"Strategy"}
				g.Expansions = []string{"Cities"}
			},
		},
		{
			name:   "empty slices keep stored values",
			req:    &domain.UpdateGameRequest{ID: 9, Mechanics: []string{}, Categories: nil},
			modify: func(*domain.Game) {},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := storedGame()
			tt.modify(want)

			repo := &fakeRepository{
				getGameFn: func(context.Context, domain.GameID) (*domain.Game, error) { return storedGame(), nil },
				updateGameFn: func(_ context.Context, g *domain.Game) (*domain.Game, error) {
					return g, nil
				},
			}

			resp, err := newTestService(repo).UpdateGame(context.Background(), tt.req)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if repo.gotID != 9 {
				t.Errorf("GetGame id = %d, want 9", repo.gotID)
			}
			if !reflect.DeepEqual(repo.gotUpdate, want) {
				t.Errorf("repository.UpdateGame got\n%+v\nwant\n%+v", repo.gotUpdate, want)
			}
			if resp == nil || !reflect.DeepEqual(resp.Game, want) {
				t.Errorf("response game = %+v, want %+v", resp, want)
			}
		})
	}
}

func Test_applyGameUpdate_KeepsStatsAndSubranks(t *testing.T) {
	g := storedGame()
	applyGameUpdate(g, &domain.UpdateGameRequest{ID: 9, Name: ptr("Z")})

	if want := storedGame(); !reflect.DeepEqual(g.Stats, want.Stats) || !reflect.DeepEqual(g.Subranks, want.Subranks) {
		t.Errorf("stats/subranks changed: %+v %+v", g.Stats, g.Subranks)
	}
}

func TestService_UpdateGame_DuplicateName(t *testing.T) {
	repo := &fakeRepository{
		getGameFn: func(context.Context, domain.GameID) (*domain.Game, error) { return storedGame(), nil },
		updateGameFn: func(context.Context, *domain.Game) (*domain.Game, error) {
			return nil, fmt.Errorf("update game 9: %w", repository.ErrAlreadyExists)
		},
	}

	resp, err := newTestService(repo).UpdateGame(context.Background(), &domain.UpdateGameRequest{ID: 9, Name: ptr("Dune")})

	if got := codeOf(err); got != codes.AlreadyExists {
		t.Fatalf("code = %v, want %v (err=%v)", got, codes.AlreadyExists, err)
	}
	if resp != nil {
		t.Errorf("resp = %+v, want nil on error", resp)
	}
}
