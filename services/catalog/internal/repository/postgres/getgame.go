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

func (r *postgresRepository) GetGames(ctx context.Context, filters *repository.GameFilters) ([]*domain.Game, error) {
	q, args := buildGetGamesQuery(filters)

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("query game: %w", err)
	}

	gameRows, err := pgx.CollectRows(rows, pgx.RowToStructByName[gameRow])
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return nil, fmt.Errorf("game: %w", repository.ErrNotFound)
	case err != nil:
		return nil, fmt.Errorf("scan game: %w", err)
	}

	var result []*domain.Game
	for _, r := range gameRows {
		result = append(result, r.toDomain())
	}

	return result, nil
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
		conds = append(conds, `coalesce(g.min_players, 0) <= `+a.add(f.MaxPlayers))
	}

	if f.PlayingTimeMax > 0 {
		conds = append(conds,
			`coalesce(nullif(g.max_play_time, 0), nullif(g.playing_time, 0), 0) between 1 and `+
				a.add(f.PlayingTimeMax))
	}

	if f.MinAge > 0 {
		conds = append(conds, `coalesce(g.min_age, 0) <= `+a.add(f.MinAge))
	}

	if len(f.Mechanics) > 0 {
		conds = append(conds,
			`coalesce(g.mechanics, '{}') @> `+a.add(f.Mechanics)+`::text[]`)
	}

	if len(f.Categories) > 0 {
		conds = append(conds,
			`coalesce(g.categories, '{}') && `+a.add(f.Categories)+`::text[]`)
	}

	if f.MinBayesAverage > 0 {
		conds = append(conds, `coalesce(g.bayes_average, 0) >= `+a.add(f.MinBayesAverage))
	}

	if f.MinUsersRated > 0 {
		conds = append(conds, `coalesce(g.users_rated, 0) >= `+a.add(int64(f.MinUsersRated)))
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
	return col + " " + dir + ", g.id asc"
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

var gameSortColumns = map[domain.SortBy]string{
	domain.SortByRank:          `coalesce((select min((sr->>'value')::int) from jsonb_array_elements(g.subranks) sr), 0)`,
	domain.SortByBayesAverage:  `coalesce(g.bayes_average, 0)`,
	domain.SortByAverage:       `coalesce(g.average, 0)`,
	domain.SortByUsersRated:    `coalesce(g.users_rated, 0)`,
	domain.SortByYearPublished: `coalesce(g.year_published, 0)`,
	domain.SortByName:          `g.name`,
	domain.SortByPlayingTime:   `coalesce(g.playing_time, 0)`,
}

func effectiveOffset(o int32) int32 {
	if o < 0 {
		return 0
	}
	return o
}
