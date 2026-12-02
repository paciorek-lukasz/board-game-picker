package postgres

import (
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/repository"
)

type postgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *postgresRepository {
	return &postgresRepository{pool: pool}
}

var _ repository.Repository = (*postgresRepository)(nil)

const userColumns = `u.id, u.username, u.display_name, u.bio, u.country, u.joined_at, u.is_active`

type userRow struct {
	ID          int64     `db:"id"`
	Username    string    `db:"username"`
	DisplayName string    `db:"display_name"`
	Bio         string    `db:"bio"`
	Country     string    `db:"country"`
	JoinedAt    time.Time `db:"joined_at"`
	IsActive    bool      `db:"is_active"`
}

func (row userRow) toDomain() *domain.User {
	return &domain.User{
		ID:          row.ID,
		Username:    row.Username,
		DisplayName: row.DisplayName,
		Bio:         row.Bio,
		Country:     row.Country,
		JoinedAt:    row.JoinedAt,
		IsActive:    row.IsActive,
	}
}
