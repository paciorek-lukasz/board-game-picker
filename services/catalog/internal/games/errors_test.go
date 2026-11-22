package games

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/repository"
)

func TestService_ContextErrorsKeepTheirCode(t *testing.T) {
	calls := map[string]func(s *Service) error{
		"GetGame": func(s *Service) error {
			_, err := s.GetGame(context.Background(), 1)
			return err
		},
		"GetGames": func(s *Service) error {
			_, err := s.GetGames(context.Background(), &domain.GetGamesRequest{})
			return err
		},
		"AddGame": func(s *Service) error {
			_, err := s.AddGame(context.Background(), &domain.AddGameRequest{Name: "Catan"})
			return err
		},
		"UpdateGame": func(s *Service) error {
			_, err := s.UpdateGame(context.Background(), &domain.UpdateGameRequest{ID: 1})
			return err
		},
		"DeleteGame": func(s *Service) error {
			_, err := s.DeleteGame(context.Background(), 1)
			return err
		},
	}

	causes := []struct {
		name string
		err  error
		code codes.Code
	}{
		{name: "deadline exceeded", err: context.DeadlineExceeded, code: codes.DeadlineExceeded},
		{name: "canceled", err: context.Canceled, code: codes.Canceled},
	}

	for method, call := range calls {
		for _, c := range causes {
			t.Run(method+"/"+c.name, func(t *testing.T) {
				wrapped := fmt.Errorf("storage: %w", c.err)
				repo := &fakeRepository{
					getGameFn:  func(context.Context, domain.GameID) (*domain.Game, error) { return storedGame(), wrapped },
					getGamesFn: func(context.Context, *repository.GameFilters) ([]*domain.Game, int64, error) { return nil, 0, wrapped },
					addGameFn: func(context.Context, *domain.AddGameRequest) (*domain.AddGameResponse, error) {
						return nil, wrapped
					},
					updateGameFn: func(context.Context, *domain.Game) (*domain.Game, error) { return nil, wrapped },
					deleteGameFn: func(context.Context, domain.GameID) error { return wrapped },
				}

				if got := codeOf(call(newTestService(repo))); got != c.code {
					t.Errorf("code = %v, want %v", got, c.code)
				}
			})
		}
	}
}

func TestService_ClientMessagesDoNotLeakStorageDetails(t *testing.T) {
	const sqlDetail = `ERROR: duplicate key value violates unique constraint "games_name_key" (SQLSTATE 23505) host=10.0.0.5 user=catalog`

	tests := []struct {
		name    string
		cause   error
		wantErr error // must still be reachable with errors.Is for logging
		code    codes.Code
		message string
	}{
		{name: "internal", cause: errors.New(sqlDetail), code: codes.Internal, message: "internal error"},
		{name: "not found", cause: fmt.Errorf("game 7: %w: %s", repository.ErrNotFound, sqlDetail), wantErr: repository.ErrNotFound, code: codes.NotFound, message: "game not found"},
		{name: "already exists", cause: fmt.Errorf("insert: %w: %s", repository.ErrAlreadyExists, sqlDetail), wantErr: repository.ErrAlreadyExists, code: codes.AlreadyExists, message: "game with this name already exists"},
		{name: "deadline exceeded", cause: fmt.Errorf("%s: %w", sqlDetail, context.DeadlineExceeded), wantErr: context.DeadlineExceeded, code: codes.DeadlineExceeded, message: "request timed out"},
		{name: "canceled", cause: fmt.Errorf("%s: %w", sqlDetail, context.Canceled), wantErr: context.Canceled, code: codes.Canceled, message: "request canceled"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepository{
				getGameFn: func(context.Context, domain.GameID) (*domain.Game, error) { return nil, tt.cause },
			}

			_, err := newTestService(repo).GetGame(context.Background(), 7)

			st := status.Convert(err)
			if st.Code() != tt.code {
				t.Fatalf("code = %v, want %v", st.Code(), tt.code)
			}
			if st.Message() != tt.message {
				t.Errorf("client message = %q, want %q", st.Message(), tt.message)
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Errorf("errors.Is(err, %v) = false, want the cause to stay reachable", tt.wantErr)
			}
			if !strings.Contains(err.Error(), "SQLSTATE 23505") {
				t.Errorf("err.Error() = %q, want full cause for server-side logs", err.Error())
			}
		})
	}
}
