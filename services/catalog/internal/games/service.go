package games

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/repository"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/repository/postgres"
)

type Service struct {
	postgresRepository repository.Repository
}

func NewServiceWithPostgresDb(postgresRepository *pgxpool.Pool) *Service {
	return &Service{postgresRepository: postgres.NewPostgresRepository(postgresRepository)}
}
