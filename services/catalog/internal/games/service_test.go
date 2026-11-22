package games

import (
	"context"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/repository"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// fakeRepository is a hand-written test double for repository.Repository.
// Each method delegates to the matching func field and records its input.
type fakeRepository struct {
	getGameFn    func(ctx context.Context, id domain.GameID) (*domain.Game, error)
	getGamesFn   func(ctx context.Context, f *repository.GameFilters) ([]*domain.Game, error)
	countGamesFn func(ctx context.Context, f *repository.GameFilters) (int64, error)
	addGameFn    func(ctx context.Context, req *domain.AddGameRequest) (*domain.AddGameResponse, error)
	updateGameFn func(ctx context.Context, g *domain.Game) (*domain.Game, error)
	deleteGameFn func(ctx context.Context, id domain.GameID) error

	calls map[string]int
	// last inputs
	gotID      domain.GameID
	gotFilters *repository.GameFilters
	gotCount   *repository.GameFilters
	gotAdd     *domain.AddGameRequest
	gotUpdate  *domain.Game
}

var _ repository.Repository = (*fakeRepository)(nil)

func (f *fakeRepository) count(name string) {
	if f.calls == nil {
		f.calls = map[string]int{}
	}
	f.calls[name]++
}

func (f *fakeRepository) GetGame(ctx context.Context, id domain.GameID) (*domain.Game, error) {
	f.count("GetGame")
	f.gotID = id
	return f.getGameFn(ctx, id)
}

func (f *fakeRepository) GetGames(ctx context.Context, fl *repository.GameFilters) ([]*domain.Game, error) {
	f.count("GetGames")
	f.gotFilters = fl
	return f.getGamesFn(ctx, fl)
}

func (f *fakeRepository) CountGames(ctx context.Context, fl *repository.GameFilters) (int64, error) {
	f.count("CountGames")
	f.gotCount = fl
	return f.countGamesFn(ctx, fl)
}

func (f *fakeRepository) AddGame(ctx context.Context, req *domain.AddGameRequest) (*domain.AddGameResponse, error) {
	f.count("AddGame")
	f.gotAdd = req
	return f.addGameFn(ctx, req)
}

func (f *fakeRepository) UpdateGame(ctx context.Context, g *domain.Game) (*domain.Game, error) {
	f.count("UpdateGame")
	f.gotUpdate = g
	return f.updateGameFn(ctx, g)
}

func (f *fakeRepository) DeleteGame(ctx context.Context, id domain.GameID) error {
	f.count("DeleteGame")
	f.gotID = id
	return f.deleteGameFn(ctx, id)
}

func newTestService(repo repository.Repository) *Service {
	return &Service{postgresRepository: repo}
}

func ptr[T any](v T) *T { return &v }

func codeOf(err error) codes.Code { return status.Code(err) }
