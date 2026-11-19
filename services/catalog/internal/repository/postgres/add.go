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

const insertGameQuery = `
	insert into games as g (
		type,
		name,
		description,
		year_published,
		min_players,
		max_players,
		playing_time,
		min_play_time,
		max_play_time,
		min_age,
		mechanics,
		categories,
		expansions,
		users_rated,
		average,
		bayes_average,
		std_dev,
		median,
		owned,
		subranks
	) values (
		$1, $2, $3,
		nullif($4::int, 0),
		nullif($5::int, 0),
		nullif($6::int, 0),
		nullif($7::int, 0),
		nullif($8::int, 0),
		nullif($9::int, 0),
		nullif($10::int, 0),
		$11::text[], $12::text[], $13::text[],
		0, 0, 0, 0, 0, 0,
		'[]'::jsonb
	)
	returning ` + getGameColumns

func (r *postgresRepository) AddGame(ctx context.Context, req *domain.AddGameRequest) (*domain.AddGameResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("add game: nil request")
	}

	rows, err := r.pool.Query(ctx, insertGameQuery,
		req.Type,
		req.Name,
		req.Description,
		req.YearPublished,
		req.MinPlayers,
		req.MaxPlayers,
		req.PlayingTime,
		req.MinPlayTime,
		req.MaxPlayTime,
		req.MinAge,
		orEmptyStrings(req.Mechanics),
		orEmptyStrings(req.Categories),
		orEmptyStrings(req.Expansions),
	)
	if err != nil {
		return nil, wrapInsertGameError(err, req.Name)
	}

	row, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[gameRow])
	if err != nil {
		return nil, wrapInsertGameError(err, req.Name)
	}

	return &domain.AddGameResponse{Game: row.toDomain()}, nil
}

func orEmptyStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func wrapInsertGameError(err error, name string) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return fmt.Errorf("insert game %q: name %w: %w", name, repository.ErrAlreadyExists, err)
	}

	return fmt.Errorf("insert game %q: %w", name, err)
}
