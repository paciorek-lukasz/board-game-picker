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

type gameRow struct {
	ID            int64            `db:"id"`
	Type          string           `db:"type"`
	Name          string           `db:"name"`
	Description   string           `db:"description"`
	YearPublished int32            `db:"year_published"`
	MinPlayers    int32            `db:"min_players"`
	MaxPlayers    int32            `db:"max_players"`
	PlayingTime   int32            `db:"playing_time"`
	MinPlayTime   int32            `db:"min_play_time"`
	MaxPlayTime   int32            `db:"max_play_time"`
	MinAge        int32            `db:"min_age"`
	Mechanics     []string         `db:"mechanics"`
	Categories    []string         `db:"categories"`
	Expansions    []string         `db:"expansions"`
	UsersRated    int64            `db:"users_rated"`
	Average       float64          `db:"average"`
	BayesAverage  float64          `db:"bayes_average"`
	StdDev        float64          `db:"std_dev"`
	Median        float64          `db:"median"`
	Owned         int64            `db:"owned"`
	Subranks      []domain.Subrank `db:"subranks"`
}

func (r gameRow) toDomain() *domain.Game {
	return &domain.Game{
		ID:            r.ID,
		Type:          r.Type,
		Name:          r.Name,
		Description:   r.Description,
		YearPublished: int(r.YearPublished),
		MinPlayers:    int(r.MinPlayers),
		MaxPlayers:    int(r.MaxPlayers),
		PlayingTime:   int(r.PlayingTime),
		MinPlayTime:   int(r.MinPlayTime),
		MaxPlayTime:   int(r.MaxPlayTime),
		MinAge:        int(r.MinAge),
		Mechanics:     r.Mechanics,
		Categories:    r.Categories,
		Expansions:    r.Expansions,
		Stats: domain.Stats{
			UsersRated:   r.UsersRated,
			Average:      r.Average,
			BayesAverage: r.BayesAverage,
			StdDev:       r.StdDev,
			Median:       r.Median,
			Owned:        r.Owned,
		},
		Subranks: r.Subranks,
	}
}

func (r *postgresRepository) UpdateGame(ctx context.Context, req *domain.Game) (*domain.Game, error) {
	return nil, nil
}

func (r *postgresRepository) DeleteGame(ctx context.Context, id domain.GameID) error {
	return nil
}
