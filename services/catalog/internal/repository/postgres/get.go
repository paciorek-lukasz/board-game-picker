package postgres

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/repository"
)

const (
	getGameColumns = `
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

	defaultGamesLimit = 50
	maxGamesLimit     = 500
)

func (r *postgresRepository) GetGame(ctx context.Context, id domain.GameID) (*domain.Game, error) {
	const q = `select ` + getGameColumns + ` from games g where g.id = $1`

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

func (r *postgresRepository) GetGames(ctx context.Context, filters *repository.GameFilters) ([]*domain.Game, int64, error) {
	// One read-only REPEATABLE READ transaction: the page and the total are
	// computed from the same snapshot, even if games change in between.
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, 0, fmt.Errorf("begin read transaction: %w", err)
	}
	// read-only transaction: nothing is lost if the rollback fails; WithoutCancel releases
	// the connection even when the request was canceled
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	q, args := buildGetGamesQuery(filters)

	rows, err := tx.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("query games: %w", err)
	}

	gameRows, err := pgx.CollectRows(rows, pgx.RowToStructByName[gameRow])
	if err != nil {
		return nil, 0, fmt.Errorf("scan games: %w", err)
	}

	countQuery, countArgs := buildGetGamesCountQuery(filters)

	var total int64
	if err := tx.QueryRow(ctx, countQuery, countArgs...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count games: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, 0, fmt.Errorf("commit read transaction: %w", err)
	}

	result := make([]*domain.Game, 0, len(gameRows))
	for _, row := range gameRows {
		result = append(result, row.toDomain())
	}

	return result, total, nil
}

func buildGetGamesQuery(f *repository.GameFilters) (string, []any) {
	if f == nil {
		f = &repository.GameFilters{}
	}

	var a argList
	where := buildGamesWhere(f, &a)

	var sb strings.Builder
	sb.WriteString(`select `)
	sb.WriteString(getGameColumns)
	sb.WriteString(` from games g`)
	sb.WriteString(where)
	sb.WriteString(` order by `)
	sb.WriteString(gameOrderBy(f.SortBy, f.SortOrder))
	sb.WriteString(` limit `)
	sb.WriteString(a.add(effectiveLimit(f.Limit)))
	sb.WriteString(` offset `)
	sb.WriteString(a.add(effectiveOffset(f.Offset)))

	return sb.String(), a.args
}

type argList struct {
	args []any
}

func (a *argList) add(v any) string {
	a.args = append(a.args, v)
	return "$" + strconv.Itoa(len(a.args))
}

func buildGetGamesCountQuery(f *repository.GameFilters) (string, []any) {
	if f == nil {
		f = &repository.GameFilters{}
	}

	var a argList
	where := buildGamesWhere(f, &a)

	return `select count(*) from games g` + where, a.args
}

func buildGamesWhere(f *repository.GameFilters, a *argList) string {
	conds := make([]string, 0, 12)

	if f.NameContains != "" {
		conds = append(conds, `g.name ilike '%' || `+a.add(f.NameContains)+`::text || '%'`)
	}

	if len(f.Types) > 0 {
		conds = append(conds, `g.type = any(`+a.add(f.Types)+`::text[])`)
	}

	if f.MinPlayers > 0 {
		conds = append(conds, `coalesce(g.max_players, 0) >= `+a.add(f.MinPlayers))
	}

	if f.MaxPlayers > 0 {
		// a NULL min_players (unknown) never matches, like for MinPlayers above
		conds = append(conds, `g.min_players <= `+a.add(f.MaxPlayers))
	}

	if f.PlayingTimeMax > 0 {
		conds = append(conds,
			`coalesce(nullif(g.max_play_time, 0), nullif(g.playing_time, 0), 0) between 1 and `+
				a.add(f.PlayingTimeMax))
	}

	if f.MinAge > 0 {
		conds = append(conds, `coalesce(g.min_age, 0) <= `+a.add(f.MinAge))
	}

	// mechanics and categories are NOT NULL, so no coalesce here: wrapping the column
	// in a function would stop PostgreSQL from using the GIN indexes on it.
	if len(f.Mechanics) > 0 {
		conds = append(conds,
			`g.mechanics @> `+a.add(f.Mechanics)+`::text[]`)
	}

	if len(f.Categories) > 0 {
		conds = append(conds,
			`g.categories && `+a.add(f.Categories)+`::text[]`)
	}

	if f.MinBayesAverage > 0 {
		conds = append(conds, `coalesce(g.bayes_average, 0) >= `+a.add(f.MinBayesAverage))
	}

	if f.MinUsersRated > 0 {
		conds = append(conds, `coalesce(g.users_rated, 0) >= `+a.add(int64(f.MinUsersRated)))
	}

	// last, so that adding it did not renumber the placeholders of the filters above.
	// A repeated id still matches its row once: the condition is tested per row of games.
	if len(f.IDs) > 0 {
		conds = append(conds, `g.id = any(`+a.add(f.IDs)+`::bigint[])`)
	}

	if len(conds) == 0 {
		return ""
	}
	return "\nwhere " + strings.Join(conds, "\n  and ")
}

func gameOrderBy(sortBy domain.SortBy, order domain.SortOrder) string {
	col, ok := gameSortColumns[sortBy]
	if !ok {
		col = "g.id"
	}

	dir := "asc"
	if order == domain.SortOrderDesc {
		dir = "desc"
	}

	if col == "g.id" {
		return col + " " + dir
	}
	return col + " " + dir + " nulls last, g.id asc"
}

func effectiveLimit(l int32) int32 {
	switch {
	case l <= 0:
		return defaultGamesLimit
	case l > maxGamesLimit:
		return maxGamesLimit
	default:
		return l
	}
}

// gameSortColumns are the sort expressions. "No data" is NULL (not 0), so that
// gameOrderBy can always put games without data at the end of the list.
var gameSortColumns = map[domain.SortBy]string{
	// best (lowest) non-zero subrank; 0 means "no rating" in the data
	domain.SortByRank:          `(select min(nullif((sr->>'value')::int, 0)) from jsonb_array_elements(g.subranks) sr)`,
	domain.SortByBayesAverage:  `nullif(g.bayes_average, 0)`,
	domain.SortByAverage:       `nullif(g.average, 0)`,
	domain.SortByUsersRated:    `nullif(g.users_rated, 0)`,
	domain.SortByYearPublished: `g.year_published`,
	domain.SortByName:          `g.name`,
	domain.SortByPlayingTime:   `g.playing_time`,
}

func effectiveOffset(o int32) int32 {
	if o < 0 {
		return 0
	}
	return o
}
