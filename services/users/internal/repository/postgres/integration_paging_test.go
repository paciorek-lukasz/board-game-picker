//go:build integration

package postgres

import (
	"context"
	"reflect"
	"testing"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/repository"
)

func TestIntegration_GetUsers_Sorting(t *testing.T) {
	ctx := context.Background()
	pool := newTestPoolWithEmptyUsersTable(t)
	insertSixKnownUsers(t, pool)
	repo := NewPostgresRepository(pool)

	tests := []struct {
		name   string
		sortBy domain.UserSortBy
		order  domain.SortOrder
		want   []int64
	}{
		{"default is by id", domain.UserSortByUnspecified, domain.SortOrderUnspecified, []int64{1, 2, 3, 4, 5, 6}},
		{"id descending", domain.UserSortByUnspecified, domain.SortOrderDesc, []int64{6, 5, 4, 3, 2, 1}},
		{"username ignores case, ascending by default", domain.UserSortByUsername, domain.SortOrderUnspecified, []int64{1, 5, 2, 3, 4, 6}},
		{"username descending", domain.UserSortByUsername, domain.SortOrderDesc, []int64{6, 4, 3, 2, 5, 1}},
		{"joined_at ascending", domain.UserSortByJoinedAt, domain.SortOrderAsc, []int64{4, 2, 1, 3, 5, 6}},
		{"joined_at descending", domain.UserSortByJoinedAt, domain.SortOrderDesc, []int64{6, 5, 3, 1, 2, 4}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			users, _, err := repo.GetUsers(ctx, &repository.UserFilters{SortBy: testCase.sortBy, SortOrder: testCase.order})
			if err != nil {
				t.Fatalf("GetUsers: %v", err)
			}
			if got := extractUserIDs(users); !reflect.DeepEqual(got, testCase.want) {
				t.Errorf("ids = %v, want %v", got, testCase.want)
			}
		})
	}
}

func TestIntegration_GetUsers_PagingAndTotal(t *testing.T) {
	ctx := context.Background()
	pool := newTestPoolWithEmptyUsersTable(t)
	insertSixKnownUsers(t, pool)
	repo := NewPostgresRepository(pool)

	activeOnly := true

	tests := []struct {
		name      string
		filters   repository.UserFilters
		want      []int64
		wantTotal int64
	}{
		{"first page", repository.UserFilters{Limit: 2}, []int64{1, 2}, 6},
		{"second page", repository.UserFilters{Limit: 2, Offset: 2}, []int64{3, 4}, 6},
		{"last page", repository.UserFilters{Limit: 2, Offset: 4}, []int64{5, 6}, 6},
		{"partial last page", repository.UserFilters{Limit: 4, Offset: 4}, []int64{5, 6}, 6},
		{"offset past the end", repository.UserFilters{Limit: 2, Offset: 10}, []int64{}, 6},
		{"total counts the filtered users, not the page", repository.UserFilters{IsActive: &activeOnly, Limit: 2, Offset: 2}, []int64{4, 6}, 4},
		{"paging follows the sort order", repository.UserFilters{SortBy: domain.UserSortByUsername, Limit: 2, Offset: 1}, []int64{5, 2}, 6},
		{"negative values mean the defaults", repository.UserFilters{Limit: -1, Offset: -3}, []int64{1, 2, 3, 4, 5, 6}, 6},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			users, total, err := repo.GetUsers(ctx, &testCase.filters)
			if err != nil {
				t.Fatalf("GetUsers: %v", err)
			}
			if got := extractUserIDs(users); !reflect.DeepEqual(got, testCase.want) {
				t.Errorf("ids = %v, want %v", got, testCase.want)
			}
			if total != testCase.wantTotal {
				t.Errorf("total = %d, want %d", total, testCase.wantTotal)
			}
		})
	}
}

func TestIntegration_GetUsers_DefaultAndMaximumPageSize(t *testing.T) {
	ctx := context.Background()
	pool := newTestPoolWithEmptyUsersTable(t)
	repo := NewPostgresRepository(pool)

	if _, err := pool.Exec(ctx, `insert into users (username) select 'user' || g from generate_series(1, 505) g`); err != nil {
		t.Fatalf("insert users: %v", err)
	}

	users, total, err := repo.GetUsers(ctx, &repository.UserFilters{})
	if err != nil {
		t.Fatalf("GetUsers: %v", err)
	}
	if len(users) != 50 || total != 505 {
		t.Errorf("default page: %d users, total %d; want 50 users, total 505", len(users), total)
	}

	users, total, err = repo.GetUsers(ctx, &repository.UserFilters{Limit: 10000})
	if err != nil {
		t.Fatalf("GetUsers: %v", err)
	}
	if len(users) != 500 || total != 505 {
		t.Errorf("page above the maximum: %d users, total %d; want 500 users, total 505", len(users), total)
	}
}
