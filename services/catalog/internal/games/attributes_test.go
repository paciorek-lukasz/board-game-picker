package games

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/repository"
)

func TestService_GetGameAttributes(t *testing.T) {
	want := &domain.GameAttributes{Categories: []string{"Economic"}, Mechanics: []string{"Deck Building"}}
	repo := &fakeRepository{getGameAttributesFn: func(context.Context) (*domain.GameAttributes, error) { return want, nil }}

	got, err := newTestService(repo).GetGameAttributes(context.Background())

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got (%+v, %v), want (%+v, nil)", got, err, want)
	}
}

func TestService_GetGameAttributes_StorageFailureIsInternal(t *testing.T) {
	repo := &fakeRepository{getGameAttributesFn: func(context.Context) (*domain.GameAttributes, error) {
		return nil, errors.New("boom")
	}}

	_, err := newTestService(repo).GetGameAttributes(context.Background())

	if codeOf(err) != codes.Internal {
		t.Errorf("err = %v, want Internal", err)
	}
}

// requestsWithAttributes are the three calls that accept categories and mechanics.
func requestsWithAttributes(categories, mechanics []string) map[string]func(*Service) error {
	ctx := context.Background()
	return map[string]func(*Service) error{
		"GetGames": func(service *Service) error {
			_, err := service.GetGames(ctx, &domain.GetGamesRequest{Categories: categories, Mechanics: mechanics})
			return err
		},
		"AddGame": func(service *Service) error {
			_, err := service.AddGame(ctx, &domain.AddGameRequest{Name: "Catan", Categories: categories, Mechanics: mechanics})
			return err
		},
		"UpdateGame": func(service *Service) error {
			_, err := service.UpdateGame(ctx, &domain.UpdateGameRequest{ID: 1, Categories: categories, Mechanics: mechanics})
			return err
		},
	}
}

func violationsByField(err error) map[string]string {
	violations := map[string]string{}
	for _, detail := range status.Convert(err).Details() {
		if badRequest, ok := detail.(*errdetails.BadRequest); ok {
			for _, violation := range badRequest.GetFieldViolations() {
				violations[violation.GetField()] += violation.GetDescription()
			}
		}
	}
	return violations
}

func TestService_RejectsCategoriesAndMechanicsThatAreNotAllowed(t *testing.T) {
	calls := requestsWithAttributes(
		[]string{"Strategy", "Strategi", "strategy"},
		[]string{"Dice Rolling", "Flying"},
	)

	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			repo := &fakeRepository{}

			err := call(newTestService(repo))

			if codeOf(err) != codes.InvalidArgument {
				t.Fatalf("err = %v, want InvalidArgument", err)
			}
			violations := violationsByField(err)
			for field, unknownValues := range map[string][]string{"categories": {`"Strategi"`, `"strategy"`}, "mechanics": {`"Flying"`}} {
				for _, value := range unknownValues {
					if !strings.Contains(violations[field], value) {
						t.Errorf("violation of %s = %q, want it to name %s", field, violations[field], value)
					}
				}
			}
			if strings.Contains(violations["categories"], `"Strategy"`) || strings.Contains(violations["mechanics"], `"Dice Rolling"`) {
				t.Errorf("violations %v name an allowed value", violations)
			}
			for _, repositoryCall := range []string{"GetGame", "GetGames", "AddGame", "UpdateGame"} {
				if repo.calls[repositoryCall] != 0 {
					t.Errorf("repository %s was called for a rejected request", repositoryCall)
				}
			}
		})
	}
}

func TestService_DoesNotReadTheAllowedValuesWhenThereIsNothingToCheck(t *testing.T) {
	repo := &fakeRepository{
		getGamesFn: func(context.Context, *repository.GameFilters) ([]*domain.Game, int64, error) { return nil, 0, nil },
		getGameFn:  func(context.Context, domain.GameID) (*domain.Game, error) { return &domain.Game{ID: 1}, nil },
		addGameFn: func(context.Context, *domain.AddGameRequest) (*domain.AddGameResponse, error) {
			return &domain.AddGameResponse{}, nil
		},
		updateGameFn: func(_ context.Context, game *domain.Game) (*domain.Game, error) { return game, nil },
	}

	for name, call := range requestsWithAttributes(nil, nil) {
		if err := call(newTestService(repo)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}

	if repo.calls["GetGameAttributes"] != 0 {
		t.Errorf("the allowed values were read %d times, want 0", repo.calls["GetGameAttributes"])
	}
}

func TestService_FailureToReadTheAllowedValuesStopsTheRequest(t *testing.T) {
	for name, call := range requestsWithAttributes([]string{"Strategy"}, nil) {
		repo := &fakeRepository{getGameAttributesFn: func(context.Context) (*domain.GameAttributes, error) {
			return nil, errors.New("boom")
		}}

		err := call(newTestService(repo))

		if codeOf(err) != codes.Internal {
			t.Errorf("%s: err = %v, want Internal", name, err)
		}
	}
}

func TestService_GetGames_ListsAttributeProblemsWithTheOthers(t *testing.T) {
	_, err := newTestService(&fakeRepository{}).GetGames(context.Background(),
		&domain.GetGamesRequest{Limit: -1, Categories: []string{"Nope"}})

	violations := violationsByField(err)
	if violations["limit"] == "" || violations["categories"] == "" {
		t.Errorf("violations = %v, want both limit and categories", violations)
	}
}
