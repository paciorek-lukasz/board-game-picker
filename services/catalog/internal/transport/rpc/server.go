package rpc

import (
	"context"

	pb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
)

type domainService interface {
	GetGames(ctx context.Context, req *domain.GetGamesRequest) (*domain.GetGamesResponse, error)
	GetGame(ctx context.Context, req *domain.GetGameRequest) (*domain.GetGameResponse, error)
	AddGame(ctx context.Context, req *domain.AddGameRequest) (*domain.AddGameResponse, error)
	DeleteGame(ctx context.Context, req *domain.DeleteGameRequest) (*domain.DeleteGameResponse, error)
	UpdateGame(ctx context.Context, req *domain.UpdateGameRequest) (*domain.UpdateGameResponse, error)
}

type GrpcServer struct {
	service domainService
	pb.UnimplementedCatalogServiceServer
}

func NewGrpcServer(svc domainService) *GrpcServer {
	return &GrpcServer{service: svc}
}

// walidacja
// mapowanie
// rzeczy
// mapowanie
// return

func (s *GrpcServer) GetGames(ctx context.Context, req *pb.GetGamesRequest) (*pb.GetGamesResponse, error) {
	// mapowanie
	// rzeczy
	// mapowanie
	// return
}
