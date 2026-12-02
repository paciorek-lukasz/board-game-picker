//go:build integration

package postgres

import (
	"context"
	"reflect"
	"testing"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/repository"
)

func TestIntegration_GetUsers_Filters(t *testing.T) {
	ctx := context.Background()
	pool := newTestPoolWithEmptyUsersTable(t)
	insertSixKnownUsers(t, pool)
	repo := NewPostgresRepository(pool)

	tests := []struct {
		name    string
		filters *repository.UserFilters
		want    []int64
	}{
		{"nil filters return everyone", nil, []int64{1, 2, 3, 4, 5, 6}},
		{"no filters return everyone", &repository.UserFilters{}, []int64{1, 2, 3, 4, 5, 6}},
		{"username fragment", &repository.UserFilters{UsernameContains: "nna"}, []int64{1, 5}},
		{"username fragment ignores case", &repository.UserFilters{UsernameContains: "ANNA"}, []int64{1, 5}},
		{"percent sign is not a wildcard", &repository.UserFilters{UsernameContains: "%"}, []int64{}},
		{"underscore is not a wildcard", &repository.UserFilters{UsernameContains: "_"}, []int64{}},
		{"one country ignores case", &repository.UserFilters{Countries: []string{"poland"}}, []int64{1, 3}},
		{"any of several countries", &repository.UserFilters{Countries: []string{"Poland", "ITALY"}}, []int64{1, 2, 3, 5}},
		{"active only", &repository.UserFilters{IsActive: boolPtr(true)}, []int64{1, 2, 4, 6}},
		{"archived only", &repository.UserFilters{IsActive: boolPtr(false)}, []int64{3, 5}},
		{"filters are combined with AND", &repository.UserFilters{Countries: []string{"Poland"}, IsActive: boolPtr(true)}, []int64{1}},
		{"fragment and state", &repository.UserFilters{UsernameContains: "ann", IsActive: boolPtr(false)}, []int64{5}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			users, total, err := repo.GetUsers(ctx, testCase.filters)
			if err != nil {
				t.Fatalf("GetUsers: %v", err)
			}
			if got := extractUserIDs(users); !reflect.DeepEqual(got, testCase.want) {
				t.Errorf("ids = %v, want %v", got, testCase.want)
			}
			if total != int64(len(testCase.want)) {
				t.Errorf("total = %d, want %d", total, len(testCase.want))
			}
		})
	}
}
