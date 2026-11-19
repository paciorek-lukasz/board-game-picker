package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/repository"
)

const updateGameQuery = `
	update games as g set
		type          = $2,
		name          = $3,
		description   = $4,
		year_published = nullif($5::int, 0),
		min_players   = nullif($6::int, 0),
		max_players   = nullif($7::int, 0),
		playing_time  = nullif($8::int, 0),
		min_play_time = nullif($9::int, 0),
		max_play_time = nullif($10::int, 0),
		min_age       = nullif($11::int, 0),
		mechanics     = $12::text[],
		categories    = $13::text[],
		expansions    = $14::text[],
		users_rated   = $15,
		average       = $16,
		bayes_average = $17,
		std_dev       = $18,
		median        = $19,
		owned         = $20,
		subranks      = $21::jsonb
	where g.id = $1
	returning ` + getGameColumns

func (r *postgresRepository) UpdateGame(ctx context.Context, req *domain.Game) (*domain.Game, error) {
	if req == nil {
		return nil, fmt.Errorf("update game: nil request")
	}

	rows, err := r.pool.Query(ctx, updateGameQuery,
		req.ID,
		req.Type,
		req.Name,
		req.Description,
		int32(req.YearPublished),
		int32(req.MinPlayers),
		int32(req.MaxPlayers),
		int32(req.PlayingTime),
		int32(req.MinPlayTime),
		int32(req.MaxPlayTime),
		int32(req.MinAge),
		orEmptyStrings(req.Mechanics),
		orEmptyStrings(req.Categories),
		orEmptyStrings(req.Expansions),
		req.Stats.UsersRated,
		req.Stats.Average,
		req.Stats.BayesAverage,
		req.Stats.StdDev,
		req.Stats.Median,
		req.Stats.Owned,
		orEmptySubranks(req.Subranks),
	)
	if err != nil {
		return nil, wrapUpdateGameError(err, req.ID)
	}

	row, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[gameRow])
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return nil, fmt.Errorf("game %d: %w", req.ID, repository.ErrNotFound)
	case err != nil:
		return nil, wrapUpdateGameError(err, req.ID)
	}

	return row.toDomain(), nil
}

// orEmptySubranks turns nil into an empty slice so the jsonb column gets '[]'
// instead of JSON null.
func orEmptySubranks(s []domain.Subrank) []domain.Subrank {
	if s == nil {
		return []domain.Subrank{}
	}
	return s
}

func wrapUpdateGameError(err error, id int64) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return fmt.Errorf("update game %d: name %w: %w", id, repository.ErrAlreadyExists, err)
	}

	return fmt.Errorf("update game %d: %w", id, err)
}
