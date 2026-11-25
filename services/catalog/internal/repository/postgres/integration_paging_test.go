//go:build integration

package postgres

import (
	"context"
	"reflect"
	"testing"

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
