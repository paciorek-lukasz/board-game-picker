package rpc

import (
	"context"
	"time"

	pb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
)

type domainService interface {
	GetGame(ctx context.Context, id domain.GameID) (*domain.GetGameResponse, error)
	GetGameAttributes(ctx context.Context) (*domain.GameAttributes, error)
	GetGames(ctx context.Context, req *domain.GetGamesRequest) (*domain.GetGamesResponse, error)
	AddGame(ctx context.Context, req *domain.AddGameRequest) (*domain.AddGameResponse, error)
	UpdateGame(ctx context.Context, req *domain.UpdateGameRequest) (*domain.UpdateGameResponse, error)
	DeleteGame(ctx context.Context, id domain.GameID) (*domain.DeleteGameResponse, error)
}

type GrpcServer struct {
	domainService domainService

	pb.UnimplementedCatalogServiceServer
}

func NewGrpcServer(domainService domainService) *GrpcServer {
	return &GrpcServer{domainService: domainService}
}

func (s *GrpcServer) GetGame(ctx context.Context, req *pb.GetGameRequest) (*pb.GetGameResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	resp, err := s.domainService.GetGame(ctx, domain.GameID(req.GetId()))
	if err != nil {
		return nil, err
	}

	mappedResponse := mapDomainGetGameResponseToProto(resp)

	return mappedResponse, nil
}

func (s *GrpcServer) GetGameAttributes(ctx context.Context, _ *pb.GetGameAttributesRequest) (*pb.GetGameAttributesResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	attributes, err := s.domainService.GetGameAttributes(ctx)
	if err != nil {
		return nil, err
	}

	return &pb.GetGameAttributesResponse{Categories: attributes.Categories, Mechanics: attributes.Mechanics}, nil
}

func (s *GrpcServer) GetGames(ctx context.Context, req *pb.GetGamesRequest) (*pb.GetGamesResponse, error) {
	domainReq := mapProtoGetGamesRequestToDomain(req)

	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	resp, err := s.domainService.GetGames(ctx, domainReq)
	if err != nil {
		return nil, err
	}

	mappedResponse := mapDomainGetGamesResponseToProto(resp)

	return mappedResponse, nil
}

func (s *GrpcServer) AddGame(ctx context.Context, req *pb.AddGameRequest) (*pb.AddGameResponse, error) {
	domainReq := mapProtoAddGameRequestToDomain(req)

	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	resp, err := s.domainService.AddGame(ctx, domainReq)
	if err != nil {
		return nil, err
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
		return nil, err
	}

	mappedResponse := mapDomainUpdateGameResponseToProto(resp)

	return mappedResponse, nil
}

func (s *GrpcServer) DeleteGame(ctx context.Context, req *pb.DeleteGameRequest) (*pb.DeleteGameResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	resp, err := s.domainService.DeleteGame(ctx, domain.GameID(req.GetId()))
	if err != nil {
		return nil, err
	}

	mappedResponse := mapDomainDeleteGameResponseToProto(resp)

	return mappedResponse, nil
}
