//go:build integration

package postgres

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/repository"
)

// Known games (see seedKnownGames):
//
//	id name              year  time bayes rated  rank
//	1  Catan             1995  90   7.0   5000   5
//	2  Pandemic          2008  45   7.5   8000   2
//	3  Wingspan          2019  70   8.0   9000   1
//	4  Dixit             2008  30   6.5   1000   9
//	5  Catan: Seafarers  1997  90   6.8   800    -
//	6  Mystery Box       -     -    -     -      -
func TestIntegration_GetGames_Sorting(t *testing.T) {
	repo := NewPostgresRepository(newTestPool(t))
	seedKnownGames(t, repo.pool)

	// Games with no data for the sorted attribute always come last, in both directions.
	tests := []struct {
		name  string
		sort  domain.SortBy
		order domain.SortOrder
		want  []int64
	}{
		{name: "default is by id", sort: domain.SortByUnspecified, order: domain.SortOrderAsc, want: []int64{1, 2, 3, 4, 5, 6}},
		{name: "name asc", sort: domain.SortByName, order: domain.SortOrderAsc, want: []int64{1, 5, 4, 6, 2, 3}},
		{name: "name desc", sort: domain.SortByName, order: domain.SortOrderDesc, want: []int64{3, 2, 6, 4, 5, 1}},
		{name: "year asc, ties by id", sort: domain.SortByYearPublished, order: domain.SortOrderAsc, want: []int64{1, 5, 2, 4, 3, 6}},
		{name: "year desc, ties by id", sort: domain.SortByYearPublished, order: domain.SortOrderDesc, want: []int64{3, 2, 4, 5, 1, 6}},
		{name: "bayes average asc", sort: domain.SortByBayesAverage, order: domain.SortOrderAsc, want: []int64{4, 5, 1, 2, 3, 6}},
		{name: "bayes average desc", sort: domain.SortByBayesAverage, order: domain.SortOrderDesc, want: []int64{3, 2, 1, 5, 4, 6}},
		{name: "average desc", sort: domain.SortByAverage, order: domain.SortOrderDesc, want: []int64{3, 2, 1, 5, 4, 6}},
		{name: "users rated asc", sort: domain.SortByUsersRated, order: domain.SortOrderAsc, want: []int64{5, 4, 1, 2, 3, 6}},
		{name: "users rated desc", sort: domain.SortByUsersRated, order: domain.SortOrderDesc, want: []int64{3, 2, 1, 4, 5, 6}},
		{name: "playing time asc, ties by id", sort: domain.SortByPlayingTime, order: domain.SortOrderAsc, want: []int64{4, 2, 3, 1, 5, 6}},
		{name: "playing time desc, ties by id", sort: domain.SortByPlayingTime, order: domain.SortOrderDesc, want: []int64{1, 5, 3, 2, 4, 6}},
		{name: "rank asc: best rank first", sort: domain.SortByRank, order: domain.SortOrderAsc, want: []int64{3, 2, 1, 4, 5, 6}},
		{name: "rank desc: worst rank first", sort: domain.SortByRank, order: domain.SortOrderDesc, want: []int64{4, 1, 2, 3, 5, 6}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			games, _, err := repo.GetGames(context.Background(), &repository.GameFilters{SortBy: tt.sort, SortOrder: tt.order})
			if err != nil {
				t.Fatalf("GetGames() error = %v", err)
			}

			if got := gameIDs(games); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ids = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIntegration_GetGames_PagingAndTotal(t *testing.T) {
	repo := NewPostgresRepository(newTestPool(t))
	seedKnownGames(t, repo.pool)

	tests := []struct {
		name      string
		filters   repository.GameFilters
		wantIDs   []int64
		wantTotal int64
	}{
		{name: "first page", filters: repository.GameFilters{Limit: 2}, wantIDs: []int64{1, 2}, wantTotal: 6},
		{name: "second page", filters: repository.GameFilters{Limit: 2, Offset: 2}, wantIDs: []int64{3, 4}, wantTotal: 6},
		{name: "last page", filters: repository.GameFilters{Limit: 2, Offset: 4}, wantIDs: []int64{5, 6}, wantTotal: 6},
		{name: "partial last page", filters: repository.GameFilters{Limit: 4, Offset: 4}, wantIDs: []int64{5, 6}, wantTotal: 6},
		{name: "offset right after the end", filters: repository.GameFilters{Limit: 2, Offset: 6}, wantIDs: []int64{}, wantTotal: 6},
		{name: "offset far beyond the end", filters: repository.GameFilters{Limit: 2, Offset: 1000}, wantIDs: []int64{}, wantTotal: 6},
		{name: "total counts all matches, not the page", filters: repository.GameFilters{Mechanics: []string{"Dice Rolling"}, Limit: 1, Offset: 1}, wantIDs: []int64{3}, wantTotal: 3},
		{name: "no matches", filters: repository.GameFilters{NameContains: "zzz-no-such-game", Limit: 10}, wantIDs: []int64{}, wantTotal: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			games, total, err := repo.GetGames(context.Background(), &tt.filters)
			if err != nil {
				t.Fatalf("GetGames() error = %v", err)
			}

			if got := gameIDs(games); !reflect.DeepEqual(got, tt.wantIDs) {
				t.Errorf("ids = %v, want %v", got, tt.wantIDs)
			}
			if total != tt.wantTotal {
				t.Errorf("total = %d, want %d", total, tt.wantTotal)
			}
		})
	}
}

// The listings sorted by rating or popularity must not sort the whole table for every page:
// an index has to serve the order, so that PostgreSQL stops after the first rows that match
// the filters. A tiny test table makes the planner prefer a sequential scan whatever the
// indexes, so the test forbids sequential scans and sorts, and then checks which index the
// plan of the real query uses.
func TestIntegration_GetGames_SortedListingsAreServedByAnIndexInTheirOrder(t *testing.T) {
	ctx := context.Background()
	pool := newTestPool(t)

	tests := []struct {
		sortBy    domain.SortBy
		wantIndex string
	}{
		{domain.SortByBayesAverage, "games_by_bayes_average"},
		{domain.SortByAverage, "games_by_average"},
		{domain.SortByUsersRated, "games_by_users_rated"},
	}

	for _, testCase := range tests {
		t.Run(testCase.wantIndex, func(t *testing.T) {
			query, args := buildGetGamesQuery(&repository.GameFilters{
				MinPlayers: 2, PlayingTimeMax: 90, SortBy: testCase.sortBy, SortOrder: domain.SortOrderDesc, Limit: 20,
			})

			transaction, err := pool.Begin(ctx)
			if err != nil {
				t.Fatalf("begin: %v", err)
			}
			defer func() { _ = transaction.Rollback(ctx) }()
			if _, err := transaction.Exec(ctx, `set local enable_seqscan = off; set local enable_sort = off`); err != nil {
				t.Fatalf("set planner options: %v", err)
			}

			rows, err := transaction.Query(ctx, "explain "+query, args...)
			if err != nil {
				t.Fatalf("explain: %v", err)
			}
			planLines, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil {
				t.Fatalf("read the plan: %v", err)
			}

			plan := strings.Join(planLines, "\n")
			if !strings.Contains(plan, testCase.wantIndex) || strings.Contains(plan, "Sort") {
				t.Errorf("plan:\n%s\nwant it to use the index %s for the order, without a sort", plan, testCase.wantIndex)
			}
		})
	}
}

// Without statistics on the expressions of the filters, PostgreSQL underestimates how many games
// match them (the estimate was 17 for 3,088 real matches), takes the index for a long walk
// and prefers to scan and sort the whole table. This test runs the real planner, with no
// planner options changed, on a table of a realistic size and shape.
func TestIntegration_GetGames_ThePlannerChoosesTheIndexForTheUsualFilters(t *testing.T) {
	ctx := context.Background()
	pool := newTestPool(t)

	if _, err := pool.Exec(ctx, `
		insert into games (type, name, min_players, max_players, playing_time, max_play_time, min_age, bayes_average, average, users_rated)
		select 'boardgame', 'generated game ' || n,
			1 + (random() * 2)::int, 2 + (random() * 6)::int,
			(15 + random() * 240)::int, (15 + random() * 240)::int, (random() * 16)::int,
			5 + random() * 3, 5 + random() * 4, (random() * 20000)::int
		from generate_series(1, 10000) as n`); err != nil {
		t.Fatalf("insert generated games: %v", err)
	}
	if _, err := pool.Exec(ctx, `analyze games`); err != nil {
		t.Fatalf("analyze: %v", err)
	}

	query, args := buildGetGamesQuery(&repository.GameFilters{
		MinPlayers: 2, PlayingTimeMax: 90, SortBy: domain.SortByBayesAverage, SortOrder: domain.SortOrderDesc, Limit: 20,
	})
	rows, err := pool.Query(ctx, "explain "+query, args...)
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	planLines, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("read the plan: %v", err)
	}

	plan := strings.Join(planLines, "\n")
	if !strings.Contains(plan, "Index Scan using games_by_bayes_average") || strings.Contains(plan, "Sort") {
		t.Errorf("plan:\n%s\nwant the index games_by_bayes_average without a sort", plan)
	}
}
