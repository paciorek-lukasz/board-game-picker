package rpc

import (
	"context"
	"fmt"
	"time"

	pb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
)

type domainService interface {
	GetGames(ctx context.Context, req *domain.GetGamesRequest) (*domain.GetGamesResponse, error)
	GetGame(ctx context.Context, req *domain.GetGameRequest) (*domain.GetGameResponse, error)
	AddGame(ctx context.Context, req *domain.AddGameRequest) (*domain.AddGameResponse, error)
	UpdateGame(ctx context.Context, req *domain.UpdateGameRequest) (*domain.UpdateGameResponse, error)
	DeleteGame(ctx context.Context, req *domain.DeleteGameRequest) (*domain.DeleteGameResponse, error)
}

type GrpcServer struct {
	domainService domainService
	pb.UnimplementedCatalogServiceServer
}

func NewGrpcServer(domainService domainService) *GrpcServer {
	return &GrpcServer{domainService: domainService}
}

func (s *GrpcServer) GetGames(ctx context.Context, req *pb.GetGamesRequest) (*pb.GetGamesResponse, error) {
	domainReq := mapProtoGetGamesRequestToDomain(req)

	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	resp, err := s.domainService.GetGames(ctx, domainReq)
	if err != nil {
		return nil, fmt.Errorf("failed to get games: %w", err)
	}

	mappedResponse := mapDomainGetGamesResponseToProto(resp)

	return mappedResponse, nil
}

func (s *GrpcServer) GetGame(ctx context.Context, req *pb.GetGameRequest) (*pb.GetGameResponse, error) {
	domainReq := mapProtoGetGameRequestToDomain(req)

	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	resp, err := s.domainService.GetGame(ctx, domainReq)
	if err != nil {
		return nil, fmt.Errorf("failed to get game: %w", err)
	}

	mappedResponse := mapDomainGetGameResponseToProto(resp)

	return mappedResponse, nil
}

func (s *GrpcServer) AddGame(ctx context.Context, req *pb.AddGameRequest) (*pb.AddGameResponse, error) {
	domainReq := mapProtoAddGameRequestToDomain(req)

	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	resp, err := s.domainService.AddGame(ctx, domainReq)
	if err != nil {
		return nil, fmt.Errorf("failed to add game: %w", err)
	}

	mappedResponse := mapDomainAddGameResponseToProto(resp)

	return mappedResponse, nil
}

func (s *GrpcServer) UpdateGame(ctx context.Context, req *pb.UpdateGameRequest) (*pb.UpdateGameResponse, error) {
	domainReq := mapProtoUpdateGameRequestToDomain(req)

	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	resp, err := s.domainService.UpdateGame(ctx, domainReq)
	if err != nil {
		return nil, fmt.Errorf("failed to update game: %w", err)
	}

	mappedResponse := mapDomainUpdateGameResponseToProto(resp)

	return mappedResponse, nil
}

func (s *GrpcServer) DeleteGame(ctx context.Context, req *pb.DeleteGameRequest) (*pb.DeleteGameResponse, error) {
	domainReq := mapProtoDeleteGameRequestToDomain(req)

	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	resp, err := s.domainService.DeleteGame(ctx, domainReq)
	if err != nil {
		return nil, fmt.Errorf("failed to delete game: %w", err)
	}

	mappedResponse := mapDomainDeleteGameResponseToProto(resp)

	return mappedResponse, nil
}
