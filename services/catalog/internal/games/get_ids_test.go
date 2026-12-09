package games

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/repository"
)

func idsUpTo(count int) []int64 {
	ids := make([]int64, count)
	for position := range ids {
		ids[position] = int64(position + 1)
	}
	return ids
}

func TestService_GetGames_AcceptsValidIds(t *testing.T) {
	tests := []struct {
		name string
		ids  []int64
	}{
		{name: "no ids means no filter by id", ids: nil},
		{name: "one id", ids: []int64{7}},
		{name: "exactly the maximum number of ids", ids: idsUpTo(maxGameIDs)},
		{name: "repeated ids are not an error and are passed on unchanged", ids: []int64{5, 5, 5}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepository{
				getGamesFn: func(context.Context, *repository.GameFilters) ([]*domain.Game, int64, error) {
					return nil, 0, nil
				},
			}

			_, err := newTestService(repo).GetGames(context.Background(), &domain.GetGamesRequest{IDs: tt.ids})

			if err != nil {
				t.Fatalf("GetGames() error = %v", err)
			}
			if !reflect.DeepEqual(repo.gotFilters.IDs, tt.ids) {
				t.Errorf("repository got IDs %v, want %v", repo.gotFilters.IDs, tt.ids)
			}
		})
	}
}

func TestService_GetGames_RejectsInvalidIds(t *testing.T) {
	tests := []struct {
		name            string
		ids             []int64
		wantDescription []string // fragments the violation must contain
	}{
		{
			name:            "more ids than the maximum",
			ids:             idsUpTo(maxGameIDs + 1),
			wantDescription: []string{"501", "500"},
		},
		{
			name:            "zero id",
			ids:             []int64{4, 0, 9},
			wantDescription: []string{"greater than 0", "0"},
		},
		{
			name:            "negative id",
			ids:             []int64{-3},
			wantDescription: []string{"greater than 0", "-3"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepository{}

			resp, err := newTestService(repo).GetGames(context.Background(), &domain.GetGamesRequest{IDs: tt.ids})

			if got := codeOf(err); got != codes.InvalidArgument {
				t.Fatalf("code = %v, want InvalidArgument (err=%v)", got, err)
			}
			if resp != nil {
				t.Errorf("resp = %+v, want nil on error", resp)
			}
			if repo.calls["GetGames"] != 0 {
				t.Errorf("repository was called %d times, want 0", repo.calls["GetGames"])
			}

			violation := firstFieldViolation(t, err)
			if violation.GetField() != "ids" {
				t.Errorf("violation field = %q, want \"ids\"", violation.GetField())
			}
			for _, fragment := range tt.wantDescription {
				if !strings.Contains(violation.GetDescription(), fragment) {
					t.Errorf("violation description %q does not contain %q", violation.GetDescription(), fragment)
				}
			}
		})
	}
}

func firstFieldViolation(t *testing.T, err error) *errdetails.BadRequest_FieldViolation {
	t.Helper()

	for _, detail := range status.Convert(err).Details() {
		if badRequest, ok := detail.(*errdetails.BadRequest); ok && len(badRequest.GetFieldViolations()) > 0 {
			return badRequest.GetFieldViolations()[0]
		}
	}
	t.Fatalf("error %v has no errdetails.BadRequest with a violation", err)
	return nil
}
