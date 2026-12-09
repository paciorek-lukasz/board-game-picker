package games

import (
	"context"
	"strings"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/repository"
)

func TestService_GetGames_AcceptsLimitsUpToTheMaximum(t *testing.T) {
	for _, limit := range []int32{0, 1, 50, maxGamesLimit} {
		repo := &fakeRepository{
			getGamesFn: func(context.Context, *repository.GameFilters) ([]*domain.Game, int64, error) {
				return nil, 0, nil
			},
		}

		_, err := newTestService(repo).GetGames(context.Background(), &domain.GetGamesRequest{Limit: limit})

		if err != nil {
			t.Errorf("limit %d: GetGames() error = %v", limit, err)
		}
		if repo.gotFilters == nil || repo.gotFilters.Limit != limit {
			t.Errorf("limit %d: repository got filters %+v, want the limit unchanged", limit, repo.gotFilters)
		}
	}
}

func TestService_GetGames_RejectsLimitAboveTheMaximum(t *testing.T) {
	repo := &fakeRepository{}

	resp, err := newTestService(repo).GetGames(context.Background(), &domain.GetGamesRequest{Limit: maxGamesLimit + 1})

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
	if violation.GetField() != "limit" {
		t.Errorf("violation field = %q, want \"limit\"", violation.GetField())
	}
	for _, fragment := range []string{"500", "501"} {
		if !strings.Contains(violation.GetDescription(), fragment) {
			t.Errorf("violation description %q does not contain %q", violation.GetDescription(), fragment)
		}
	}
}

func TestService_GetGames_ListsEveryProblemOfTheRequest(t *testing.T) {
	req := &domain.GetGamesRequest{Limit: maxGamesLimit + 1, IDs: []int64{0}}

	_, err := newTestService(&fakeRepository{}).GetGames(context.Background(), req)

	if got := codeOf(err); got != codes.InvalidArgument {
		t.Fatalf("code = %v, want InvalidArgument (err=%v)", got, err)
	}

	var fields []string
	for _, detail := range status.Convert(err).Details() {
		if badRequest, ok := detail.(*errdetails.BadRequest); ok {
			for _, violation := range badRequest.GetFieldViolations() {
				fields = append(fields, violation.GetField())
			}
		}
	}
	if len(fields) != 2 || fields[0] != "limit" || fields[1] != "ids" {
		t.Errorf("violated fields = %v, want [limit ids]", fields)
	}
}

func TestService_GetGames_RejectsNegativeLimitAndOffset(t *testing.T) {
	tests := []struct {
		name      string
		req       *domain.GetGamesRequest
		wantField string
	}{
		{name: "negative limit", req: &domain.GetGamesRequest{Limit: -1}, wantField: "limit"},
		{name: "negative offset", req: &domain.GetGamesRequest{Offset: -5}, wantField: "offset"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepository{}

			resp, err := newTestService(repo).GetGames(context.Background(), tt.req)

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
			if violation.GetField() != tt.wantField {
				t.Errorf("violation field = %q, want %q", violation.GetField(), tt.wantField)
			}
			if !strings.Contains(violation.GetDescription(), "negative") {
				t.Errorf("violation description %q does not say the value is negative", violation.GetDescription())
			}
		})
	}
}

func TestService_GetGames_AcceptsOffsetZeroAndAbove(t *testing.T) {
	for _, offset := range []int32{0, 1, 100000} {
		repo := &fakeRepository{
			getGamesFn: func(context.Context, *repository.GameFilters) ([]*domain.Game, int64, error) {
				return nil, 0, nil
			},
		}

		if _, err := newTestService(repo).GetGames(context.Background(), &domain.GetGamesRequest{Offset: offset}); err != nil {
			t.Errorf("offset %d: GetGames() error = %v", offset, err)
		}
	}
}
