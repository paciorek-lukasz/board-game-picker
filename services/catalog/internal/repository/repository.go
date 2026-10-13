package repository

import (
	"context"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
)

type Repository interface {
	GetGame(ctx context.Context, id domain.GameID) (*domain.Game, error)
	GetGames(ctx context.Context, req *domain.GetGamesRequest) ([]*domain.Game, error)
	AddGame(ctx context.Context, req *domain.AddGameRequest) (*domain.AddGameResponse, error)
	UpdateGame(ctx context.Context, req *domain.Game) (*domain.Game, error)
	DeleteGame(ctx context.Context, id domain.GameID) error
}
