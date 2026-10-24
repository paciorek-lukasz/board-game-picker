package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/repository"
)

type postgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *postgresRepository {
	return &postgresRepository{
		pool: pool,
	}
}

var _ repository.Repository = (*postgresRepository)(nil)

func (r *postgresRepository) GetGames(ctx context.Context, filters *repository.GameFilters) ([]*domain.Game, error) {
	return nil, nil
}

func (r *postgresRepository) AddGame(ctx context.Context, req *domain.AddGameRequest) (*domain.AddGameResponse, error) {
	return nil, nil
}

func (r *postgresRepository) UpdateGame(ctx context.Context, req *domain.Game) (*domain.Game, error) {
	return nil, nil
}

func (r *postgresRepository) DeleteGame(ctx context.Context, id domain.GameID) error {
	return nil
}
