// Package postgres stores the data of the auth service in PostgreSQL.
package postgres

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/repository"
)

type postgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *postgresRepository {
	return &postgresRepository{pool: pool}
}

var _ repository.Repository = (*postgresRepository)(nil)
