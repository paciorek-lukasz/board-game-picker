package postgres

import (
	"reflect"
	"strings"
	"testing"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/repository"
)

func TestBuildGetGamesQuery_NoFilters(t *testing.T) {
	q, args := buildGetGamesQuery(nil)

	if !strings.Contains(q, " from games g") {
		t.Fatalf("query has no FROM clause:\n%s", q)
	}
	if strings.Contains(q, "where") {
		t.Fatalf("query should not contain WHERE without filters:\n%s", q)
	}
	if !strings.Contains(q, "order by g.id asc") {
		t.Fatalf("query has no default ordering:\n%s", q)
	}
	if !strings.Contains(q, "limit $1") {
		t.Fatalf("query has no limit placeholder:\n%s", q)
	}
	if !strings.Contains(q, "offset $2") {
		t.Fatalf("query has no offset placeholder:\n%s", q)
	}

	wantArgs := []any{int32(defaultGamesLimit), int32(0)}
	if !reflect.DeepEqual(args, wantArgs) {
		t.Fatalf("args = %#v, want %#v", args, wantArgs)
	}
}

func TestBuildGetGamesQuery_AllFilters(t *testing.T) {
	filters := &repository.GameFilters{
		NameContains:    "catan",
		Types:           []string{"boardgame"},
		MinPlayers:      2,
		MaxPlayers:      4,
		PlayingTimeMax:  60,
		MinAge:          10,
		Mechanics:       []string{"Dice"},
		Categories:      []string{"Strategy"},
		MinBayesAverage: 7.5,
		MinUsersRated:   100,
		SortBy:          domain.SortByName,
		SortOrder:       domain.SortOrderDesc,
		Limit:           20,
		Offset:          40,
	}

	q, args := buildGetGamesQuery(filters)

	fragments := []string{
		`g.name ilike '%' || $1::text || '%'`,
		`g.type = any($2::text[])`,
		`coalesce(g.max_players, 0) >= $3`,
		`g.min_players <= $4`,
		`coalesce(nullif(g.max_play_time, 0), nullif(g.playing_time, 0), 0) between 1 and $5`,
		`coalesce(g.min_age, 0) <= $6`,
		`g.mechanics @> $7::text[]`,
		`g.categories && $8::text[]`,
		`coalesce(g.bayes_average, 0) >= $9`,
		`coalesce(g.users_rated, 0) >= $10`,
		`order by g.name desc nulls last, g.id asc`,
		`limit $11`,
		`offset $12`,
	}

	for _, fragment := range fragments {
		if !strings.Contains(q, fragment) {
			t.Fatalf("query is missing fragment %q:\n%s", fragment, q)
		}
	}

	wantArgs := []any{
		"catan",
		[]string{"boardgame"},
		int32(2),
		int32(4),
		int32(60),
		int32(10),
		[]string{"Dice"},
		[]string{"Strategy"},
		7.5,
		int64(100),
		int32(20),
		int32(40),
	}
	if !reflect.DeepEqual(args, wantArgs) {
		t.Fatalf("args = %#v, want %#v", args, wantArgs)
	}

	assertPlaceholdersContiguous(t, q, 12)
}

func TestBuildGetGamesQuery_SkipsEmptyFilters(t *testing.T) {
	filters := &repository.GameFilters{
		Types:      []string{},
		Mechanics:  nil,
		Categories: nil,
	}

	q, args := buildGetGamesQuery(filters)

	if strings.Contains(q, "where") {
		t.Fatalf("empty slices should not produce WHERE conditions:\n%s", q)
	}
	if strings.Contains(q, "any(") {
		t.Fatalf("empty slice filter leaked into query:\n%s", q)
	}

	wantArgs := []any{int32(defaultGamesLimit), int32(0)}
	if !reflect.DeepEqual(args, wantArgs) {
		t.Fatalf("args = %#v, want %#v", args, wantArgs)
	}
}

func TestBuildGetGamesCountQuery(t *testing.T) {
	filters := &repository.GameFilters{
		NameContains: "catan",
	}

	q, args := buildGetGamesCountQuery(filters)

	if !strings.HasPrefix(q, "select count(*) from games g") {
		t.Fatalf("unexpected count query:\n%s", q)
	}
	if strings.Contains(q, "order by") || strings.Contains(q, "limit") {
		t.Fatalf("count query must not paginate:\n%s", q)
	}
	if !strings.Contains(q, "where g.name ilike") {
		t.Fatalf("count query lost the WHERE clause:\n%s", q)
	}

	wantArgs := []any{"catan"}
	if !reflect.DeepEqual(args, wantArgs) {
		t.Fatalf("args = %#v, want %#v", args, wantArgs)
	}

	assertPlaceholdersContiguous(t, q, 1)
}

func TestBuildGetGamesCountQuery_NilFilters(t *testing.T) {
	q, args := buildGetGamesCountQuery(nil)

	if q != "select count(*) from games g" {
		t.Fatalf("query = %q, want bare count", q)
	}
	if len(args) != 0 {
		t.Fatalf("args = %#v, want none", args)
	}
}

func TestGameOrderBy(t *testing.T) {
	tests := []struct {
		name    string
		sortBy  domain.SortBy
		order   domain.SortOrder
		want    string
		contain string
	}{
		{
			name:   "unspecified defaults to id asc",
			sortBy: domain.SortByUnspecified,
			order:  domain.SortOrderUnspecified,
			want:   "g.id asc",
		},
		{
			name:   "id with desc has no tie-breaker",
			sortBy: domain.SortByUnspecified,
			order:  domain.SortOrderDesc,
			want:   "g.id desc",
		},
		{
			name:   "name asc gets id tie-breaker",
			sortBy: domain.SortByName,
			order:  domain.SortOrderAsc,
			want:   "g.name asc nulls last, g.id asc",
		},
		{
			name:   "bayes average desc",
			sortBy: domain.SortByBayesAverage,
			order:  domain.SortOrderDesc,
			want:   "nullif(g.bayes_average, 0) desc nulls last, g.id asc",
		},
		{
			name:    "rank uses subranks jsonb",
			sortBy:  domain.SortByRank,
			order:   domain.SortOrderAsc,
			contain: "jsonb_array_elements(g.subranks)",
		},
		{
			name:   "unknown sort falls back to id",
			sortBy: domain.SortBy(99),
			order:  domain.SortOrderAsc,
			want:   "g.id asc",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := gameOrderBy(tt.sortBy, tt.order)

			if tt.want != "" && got != tt.want {
				t.Fatalf("gameOrderBy() = %q, want %q", got, tt.want)
			}
			if tt.contain != "" && !strings.Contains(got, tt.contain) {
				t.Fatalf("gameOrderBy() = %q, want it to contain %q", got, tt.contain)
			}
		})
	}
}

func TestEffectiveLimit(t *testing.T) {
	tests := []struct {
		in   int32
		want int32
	}{
		{in: -1, want: defaultGamesLimit},
		{in: 0, want: defaultGamesLimit},
		{in: 1, want: 1},
		{in: 500, want: 500},
		{in: 501, want: maxGamesLimit},
	}

	for _, tt := range tests {
		if got := effectiveLimit(tt.in); got != tt.want {
			t.Errorf("effectiveLimit(%d) = %d, want %d", tt.in, got, tt.want)
		}
	}
}

func TestEffectiveOffset(t *testing.T) {
	tests := []struct {
		in   int32
		want int32
	}{
		{in: -5, want: 0},
		{in: 0, want: 0},
		{in: 42, want: 42},
	}

	for _, tt := range tests {
		if got := effectiveOffset(tt.in); got != tt.want {
			t.Errorf("effectiveOffset(%d) = %d, want %d", tt.in, got, tt.want)
		}
	}
}

func TestBuildGetGamesQuery_IdsFilter(t *testing.T) {
	filters := &repository.GameFilters{IDs: []int64{30, 5, 12}}

	q, args := buildGetGamesQuery(filters)

	if !strings.Contains(q, `g.id = any($1::bigint[])`) {
		t.Fatalf("query has no filter by ids:\n%s", q)
	}

	wantArgs := []any{[]int64{30, 5, 12}, int32(defaultGamesLimit), int32(0)}
	if !reflect.DeepEqual(args, wantArgs) {
		t.Fatalf("args = %#v, want %#v", args, wantArgs)
	}

	assertPlaceholdersContiguous(t, q, 3)
}

func TestBuildGetGamesQuery_IdsFilterComesAfterOtherFilters(t *testing.T) {
	filters := &repository.GameFilters{
		NameContains: "catan",
		MinPlayers:   2,
		IDs:          []int64{1, 2},
		Limit:        10,
	}

	q, args := buildGetGamesQuery(filters)

	for _, fragment := range []string{
		`g.name ilike '%' || $1::text || '%'`,
		`coalesce(g.max_players, 0) >= $2`,
		`g.id = any($3::bigint[])`,
		`limit $4`,
		`offset $5`,
	} {
		if !strings.Contains(q, fragment) {
			t.Fatalf("query is missing fragment %q:\n%s", fragment, q)
		}
	}

	wantArgs := []any{"catan", int32(2), []int64{1, 2}, int32(10), int32(0)}
	if !reflect.DeepEqual(args, wantArgs) {
		t.Fatalf("args = %#v, want %#v", args, wantArgs)
	}

	assertPlaceholdersContiguous(t, q, 5)
}

func TestBuildGetGamesCountQuery_IdsFilter(t *testing.T) {
	filters := &repository.GameFilters{IDs: []int64{30, 5, 12}, Limit: 2, Offset: 1}

	q, args := buildGetGamesCountQuery(filters)

	if !strings.Contains(q, `where g.id = any($1::bigint[])`) {
		t.Fatalf("count query has no filter by ids:\n%s", q)
	}
	if !reflect.DeepEqual(args, []any{[]int64{30, 5, 12}}) {
		t.Fatalf("args = %#v", args)
	}
}
