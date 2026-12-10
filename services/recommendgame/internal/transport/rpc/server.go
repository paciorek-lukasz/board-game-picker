// Package rpc is the gRPC transport of the recommendgame service.
package rpc

import (
	"context"

	pb "github.com/paciorek-lukasz/board-game-picker/proto/recommendgame"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
)

// Recommender is the logic behind the RPCs. Its errors are gRPC status errors.
type Recommender interface {
	GetRandomGameForTonight(ctx context.Context, request *domain.RandomGameRequest) (*domain.Game, error)
	GetRecommendation(ctx context.Context, request *domain.RecommendationRequest) ([]domain.Game, error)
}

// Server implements the RecommendGameService. The RPCs that are not written yet answer
// Unimplemented.
type Server struct {
	pb.UnimplementedRecommendGameServiceServer

	recommender Recommender
}

func NewGrpcServer(recommender Recommender) *Server { return &Server{recommender: recommender} }

func (server *Server) GetRandomGameForTonight(ctx context.Context, request *pb.GetRandomGameForTonightRequest) (*pb.GetRandomGameForTonightResponse, error) {
	game, err := server.recommender.GetRandomGameForTonight(ctx, toDomainRandomGameRequest(request))
	if err != nil {
		return nil, err
	}

	return &pb.GetRandomGameForTonightResponse{Game: toProtoGame(*game)}, nil
}

func (server *Server) GetRecommendation(ctx context.Context, request *pb.GetRecommendationRequest) (*pb.GetRecommendationResponse, error) {
	games, err := server.recommender.GetRecommendation(ctx, toDomainRecommendationRequest(request))
	if err != nil {
		return nil, err
	}

	response := &pb.GetRecommendationResponse{}
	for _, game := range games {
		response.Games = append(response.Games, toProtoGame(game))
	}
	return response, nil
}
