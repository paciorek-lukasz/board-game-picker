package service

import (
	"context"
	"fmt"
	"slices"

	"golang.org/x/sync/errgroup"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/scoring"
)

const (
	// candidatePoolSize is how many of the best rated games meeting the conditions are considered.
	// Every one of them comes from the catalog whole, with its description and expansions, and a pool
	// of 500 took recommendgame and the catalog to 57-62 of their 64 MiB under load; 250 halves that.
	candidatePoolSize = 250
	// maxRecommendations is how many games a recommendation has at most.
	maxRecommendations = 10
)

// GetRecommendation returns base games the user does not have on the shelf (owned or wishlist)
// that meet the conditions, ordered by the preferences. No game is not an error.
func (service *Service) GetRecommendation(ctx context.Context, request *domain.RecommendationRequest) ([]domain.Game, error) {
	if request == nil {
		return nil, missingRequestError()
	}

	ctx, cancel := context.WithTimeout(ctx, service.requestTimeout)
	defer cancel()

	if err := service.checkRecommendationRequest(ctx, request); err != nil {
		return nil, err
	}

	shelf, candidates, err := service.shelfAndCandidates(ctx, request)
	if err != nil {
		return nil, toDependencyError(ctx, err, "prepare a recommendation")
	}

	unknownToTheUser := withoutShelfGames(candidates, shelf)

	return scoring.RankByPreferences(unknownToTheUser, request.Mechanics, request.Categories, maxRecommendations), nil
}

// checkRecommendationRequest reports every problem of the request. The catalog is asked for the
// allowed values only when there are preferences; if it cannot answer, the problems that do not
// depend on it are still reported.
func (service *Service) checkRecommendationRequest(ctx context.Context, request *domain.RecommendationRequest) error {
	violations := recommendationViolations(request)

	if len(request.Mechanics) > 0 || len(request.Categories) > 0 {
		allowed, err := service.games.GetGameAttributes(ctx)
		switch {
		case err == nil:
			violations = append(violations, preferenceViolations(request, allowed)...)
		case len(violations) == 0:
			return toDependencyError(ctx, err, "get the allowed categories and mechanics")
		}
	}

	if len(violations) > 0 {
		return newBadRequestError(violations)
	}
	return nil
}

// shelfAndCandidates asks the users and the catalog service at the same time. The first failure
// cancels the other call.
func (service *Service) shelfAndCandidates(ctx context.Context, request *domain.RecommendationRequest) (
	shelf []domain.ShelfItem, candidates []domain.Game, err error,
) {
	group, groupCtx := errgroup.WithContext(ctx)

	group.Go(func() error {
		var err error
		shelf, err = service.shelves.GetShelf(groupCtx, request.UserID, domain.ShelfSectionAll)
		if err != nil {
			return fmt.Errorf("get the shelf of the user: %w", err)
		}
		return nil
	})
	group.Go(func() error {
		var err error
		candidates, _, err = service.games.GetGames(groupCtx, candidateQuery(request))
		if err != nil {
			return fmt.Errorf("get the candidate games: %w", err)
		}
		return nil
	})

	if err := group.Wait(); err != nil {
		return nil, nil, err
	}
	return shelf, candidates, nil
}

// candidateQuery carries the conditions only: the preferences order the games, they do not
// exclude any.
func candidateQuery(request *domain.RecommendationRequest) domain.GameQuery {
	query := domain.GameQuery{
		Types: []string{domain.GameTypeBoardGame},
		Sort:  domain.GameSortBestRated,
		Limit: candidatePoolSize,
	}
	if request.PlayersCount != nil {
		query.MinPlayers, query.MaxPlayers = *request.PlayersCount, *request.PlayersCount
	}
	if request.PlayingTimeMax != nil {
		query.PlayingTimeMax = *request.PlayingTimeMax
	}
	if request.MinAge != nil {
		query.MinAge = *request.MinAge
	}
	if request.MinBayesAverage != nil {
		query.MinBayesAverage = *request.MinBayesAverage
	}
	return query
}

func withoutShelfGames(games []domain.Game, shelf []domain.ShelfItem) []domain.Game {
	onShelf := make(map[int64]bool, len(shelf))
	for _, item := range shelf {
		onShelf[item.GameID] = true
	}
	return slices.DeleteFunc(slices.Clone(games), func(game domain.Game) bool { return onShelf[game.ID] })
}

func preferenceViolations(request *domain.RecommendationRequest, allowed domain.GameAttributes) []*errdetails.BadRequest_FieldViolation {
	var violations []*errdetails.BadRequest_FieldViolation

	for _, checked := range []struct {
		field   string
		values  []string
		allowed []string
	}{
		{field: "criteria.mechanics", values: request.Mechanics, allowed: allowed.Mechanics},
		{field: "criteria.categories", values: request.Categories, allowed: allowed.Categories},
	} {
		if unknown := valuesNotIn(checked.values, checked.allowed); len(unknown) > 0 {
			violations = append(violations, &errdetails.BadRequest_FieldViolation{
				Field:       checked.field,
				Description: "unknown values: " + describeValues(unknown),
			})
		}
	}

	return violations
}
