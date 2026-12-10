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
	// GetGames returns the requested page of games and the total number of games
	// matching the filters (ignoring limit/offset). Both come from one consistent snapshot.
	GetGames(ctx context.Context, filters *GameFilters) (games []*domain.Game, total int64, err error)
	// GetGameAttributes returns the allowed categories and mechanics, sorted by name.
	GetGameAttributes(ctx context.Context) (*domain.GameAttributes, error)
	AddGame(ctx context.Context, req *domain.AddGameRequest) (*domain.AddGameResponse, error)
	UpdateGame(ctx context.Context, req *domain.Game) (*domain.Game, error)
	DeleteGame(ctx context.Context, id domain.GameID) error
}
