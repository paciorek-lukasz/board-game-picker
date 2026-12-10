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
