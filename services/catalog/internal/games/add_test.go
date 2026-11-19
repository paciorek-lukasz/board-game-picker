package games

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"google.golang.org/grpc/codes"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/repository"
)

func TestService_AddGame(t *testing.T) {
	validReq := &domain.AddGameRequest{Type: "boardgame", Name: "Catan", MinPlayers: 3}

	tests := []struct {
		name      string
		req       *domain.AddGameRequest
		repoErr   error
		wantCode  codes.Code
		wantCalls int
	}{
		{name: "success", req: validReq, wantCode: codes.OK, wantCalls: 1},
		{name: "nil request", req: nil, wantCode: codes.InvalidArgument},
		{name: "empty name", req: &domain.AddGameRequest{Name: ""}, wantCode: codes.InvalidArgument},
		{name: "whitespace name", req: &domain.AddGameRequest{Name: "   "}, wantCode: codes.InvalidArgument},
		{name: "repository error", req: validReq, repoErr: errors.New("boom"), wantCode: codes.Internal, wantCalls: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepository{
				addGameFn: func(_ context.Context, req *domain.AddGameRequest) (*domain.AddGameResponse, error) {
					if tt.repoErr != nil {
						return nil, tt.repoErr
					}
					return &domain.AddGameResponse{Game: &domain.Game{ID: 7, Name: req.Name}}, nil
				},
			}

			resp, err := newTestService(repo).AddGame(context.Background(), tt.req)

			if got := codeOf(err); got != tt.wantCode {
				t.Fatalf("code = %v, want %v (err=%v)", got, tt.wantCode, err)
			}
			if got := repo.calls["AddGame"]; got != tt.wantCalls {
				t.Errorf("repository AddGame calls = %d, want %d", got, tt.wantCalls)
			}
			if tt.wantCode != codes.OK {
				if resp != nil {
					t.Errorf("resp = %+v, want nil on error", resp)
				}
				return
			}
			if resp == nil || resp.Game == nil || resp.Game.ID != 7 || resp.Game.Name != "Catan" {
				t.Errorf("unexpected response: %+v", resp)
			}
			if repo.gotAdd != tt.req {
				t.Errorf("repository received %+v, want the original request", repo.gotAdd)
			}
		})
	}
}

func TestService_AddGame_DuplicateName(t *testing.T) {
	repo := &fakeRepository{
		addGameFn: func(context.Context, *domain.AddGameRequest) (*domain.AddGameResponse, error) {
			return nil, fmt.Errorf("insert game %q: %w", "Catan", repository.ErrAlreadyExists)
		},
	}

	resp, err := newTestService(repo).AddGame(context.Background(), &domain.AddGameRequest{Name: "Catan"})

	if got := codeOf(err); got != codes.AlreadyExists {
		t.Fatalf("code = %v, want %v (err=%v)", got, codes.AlreadyExists, err)
	}
	if resp != nil {
		t.Errorf("resp = %+v, want nil on error", resp)
	}
}
