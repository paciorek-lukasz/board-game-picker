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
		if errors.Is(err, repository.ErrNotFound) {
			return nil, status.Errorf(codes.NotFound, "game not found: %v", err)
		}

		return nil, status.Errorf(codes.Internal, "failed to get game from storage: %v", err)
	}

	return &domain.GetGameResponse{
		Game: game,
	}, nil
}

func (s *Service) GetGames(ctx context.Context, req *domain.GetGamesRequest) (*domain.GetGamesResponse, error) {
	resp, err := s.postgresRepository.GetGames(ctx, prepareGameFilters(req))
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, status.Errorf(codes.NotFound, "games not found: %v", err)
		}

		return nil, status.Errorf(codes.Internal, "failed to get games from storage: %v", err)
	}

	return &domain.GetGamesResponse{
		Games: resp,
		Total: int64(len(resp)),
	}, nil
}

func prepareGameFilters(req *domain.GetGamesRequest) *repository.GameFilters {
	return &repository.GameFilters{
		NameContains:      req.NameContains,
		Types:             req.Types,
		MinPlayers:        req.MinPlayers,
		MaxPlayers:        req.MaxPlayers,
		PlayingTimeMax:    req.PlayingTimeMax,
		MinAge:            req.MinAge,
		Mechanics:         req.Mechanics,
		Categories:        req.Categories,
		MinBayesAverage:   req.MinBayesAverage,
		MinUsersRated:     req.MinUsersRated,
		ExcludeExpansions: req.ExcludeExpansions,
		SortBy:            req.SortBy,
		SortOrder:         req.SortOrder,
		Limit:             req.Limit,
		Offset:            req.Offset,
	}
}
