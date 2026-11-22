package repository

import (
	"context"
	"errors"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrAlreadyExists = errors.New("already exists")
)

type Repository interface {
	GetGame(ctx context.Context, id domain.GameID) (*domain.Game, error)
	GetGames(ctx context.Context, filters *GameFilters) ([]*domain.Game, error)
	// CountGames returns how many games match the filters, ignoring paging (limit/offset).
	CountGames(ctx context.Context, filters *GameFilters) (int64, error)
	AddGame(ctx context.Context, req *domain.AddGameRequest) (*domain.AddGameResponse, error)
	UpdateGame(ctx context.Context, req *domain.Game) (*domain.Game, error)
	DeleteGame(ctx context.Context, id domain.GameID) error
}
