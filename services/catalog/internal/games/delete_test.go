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

func TestService_DeleteGame(t *testing.T) {
	tests := []struct {
		name      string
		id        domain.GameID
		repoErr   error
		wantCode  codes.Code
		wantCalls int
	}{
		{name: "success", id: 5, wantCode: codes.OK, wantCalls: 1},
		{name: "zero id", id: 0, wantCode: codes.InvalidArgument},
		{name: "negative id", id: -3, wantCode: codes.InvalidArgument},
		{name: "not found", id: 5, repoErr: fmt.Errorf("game 5: %w", repository.ErrNotFound), wantCode: codes.NotFound, wantCalls: 1},
		{name: "repository error", id: 5, repoErr: errors.New("boom"), wantCode: codes.Internal, wantCalls: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepository{
				deleteGameFn: func(context.Context, domain.GameID) error { return tt.repoErr },
			}

			resp, err := newTestService(repo).DeleteGame(context.Background(), tt.id)

			if got := codeOf(err); got != tt.wantCode {
				t.Fatalf("code = %v, want %v (err=%v)", got, tt.wantCode, err)
			}
			if got := repo.calls["DeleteGame"]; got != tt.wantCalls {
				t.Errorf("repository DeleteGame calls = %d, want %d", got, tt.wantCalls)
			}
			if tt.wantCode != codes.OK {
				if resp != nil {
					t.Errorf("resp = %+v, want nil on error", resp)
				}
				return
			}
			if resp == nil || !resp.Deleted {
				t.Errorf("resp = %+v, want Deleted=true", resp)
			}
			if repo.gotID != tt.id {
				t.Errorf("repository received id %d, want %d", repo.gotID, tt.id)
			}
		})
	}
}
