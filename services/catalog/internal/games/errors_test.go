package games

import (
	"context"
	"fmt"
	"testing"

	"google.golang.org/grpc/codes"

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
					getGamesFn: func(context.Context, *repository.GameFilters) ([]*domain.Game, error) { return nil, wrapped },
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
