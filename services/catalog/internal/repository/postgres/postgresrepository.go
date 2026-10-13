package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
)

type PostgresRepository struct{}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{}
}

func (r *PostgresRepository) GetGame(ctx context.Context, id int64) (*domain.Game, error) {}

func (r *PostgresRepository) GetGames(ctx context.Context, req *domain.GetGamesRequest) ([]*domain.Game, error) {
}

func (r *PostgresRepository) AddGame(ctx context.Context, req *domain.AddGameRequest) (*domain.AddGameResponse, error) {
}

func (r *PostgresRepository) UpdateGame(ctx context.Context, req *domain.Game) (*domain.Game, error) {
}

func (r *PostgresRepository) DeleteGame(ctx context.Context, id int64) error {}
