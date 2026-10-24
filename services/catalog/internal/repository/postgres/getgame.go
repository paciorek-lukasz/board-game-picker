package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/repository"
)

const gameColumns = `
    g.id,
    g.type,
    g.name,
    g.description,
    coalesce(g.year_published, 0) as year_published,
    coalesce(g.min_players,    0) as min_players,
    coalesce(g.max_players,    0) as max_players,
    coalesce(g.playing_time,   0) as playing_time,
    coalesce(g.min_play_time,  0) as min_play_time,
    coalesce(g.max_play_time,  0) as max_play_time,
    coalesce(g.min_age,        0) as min_age,
    g.mechanics,
    g.categories,
    g.expansions,
    g.users_rated,
    g.average,
    g.bayes_average,
    g.std_dev,
    g.median,
    g.owned,
    g.subranks`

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

func (r *postgresRepository) GetGame(ctx context.Context, id domain.GameID) (*domain.Game, error) {
	const q = `select ` + gameColumns + ` from games g where g.id = $1`

	rows, err := r.pool.Query(ctx, q, int64(id))
	if err != nil {
		return nil, fmt.Errorf("query game %d: %w", id, err)
	}

	row, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[gameRow])
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return nil, fmt.Errorf("game %d: %w", id, repository.ErrNotFound)
	case err != nil:
		return nil, fmt.Errorf("scan game %d: %w", id, err)
	}

	return row.toDomain(), nil
}
