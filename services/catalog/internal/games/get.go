package games

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/repository"
)

var (
	ErrInvalidID = errors.New("invalid or missing id")
)

func (s *Service) GetGame(ctx context.Context, id domain.GameID) (*domain.GetGameResponse, error) {
	if !id.Valid() {
		return nil, status.Errorf(codes.InvalidArgument, "%v: %d", ErrInvalidID, id)
	}

	game, err := s.postgresRepository.GetGame(ctx, id)
	if err != nil {
		return nil, toStatusError(err, "failed to get game from storage")
	}

	return &domain.GetGameResponse{
		Game: game,
	}, nil
}

func (s *Service) GetGames(ctx context.Context, req *domain.GetGamesRequest) (*domain.GetGamesResponse, error) {
	attributeProblems, err := s.attributeViolations(ctx, req.Categories, req.Mechanics)
	if err != nil {
		return nil, err
	}
	if violations := append(getGamesViolations(req), attributeProblems...); len(violations) > 0 {
		return nil, newBadRequestError(violations)
	}

	games, total, err := s.postgresRepository.GetGames(ctx, prepareGameFilters(req))
	if err != nil {
		return nil, toStatusError(err, "failed to get games from storage")
	}

	return &domain.GetGamesResponse{
		Games: games,
		Total: total,
	}, nil
}

func prepareGameFilters(req *domain.GetGamesRequest) *repository.GameFilters {
	return &repository.GameFilters{
		NameContains:    req.NameContains,
		Types:           req.Types,
		MinPlayers:      req.MinPlayers,
		MaxPlayers:      req.MaxPlayers,
		PlayingTimeMax:  req.PlayingTimeMax,
		MinAge:          req.MinAge,
		Mechanics:       req.Mechanics,
		Categories:      req.Categories,
		MinBayesAverage: req.MinBayesAverage,
		MinUsersRated:   req.MinUsersRated,
		SortBy:          req.SortBy,
		SortOrder:       req.SortOrder,
		Limit:           req.Limit,
		Offset:          req.Offset,
		IDs:             req.IDs,
	}
}
