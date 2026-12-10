package rpc

import (
	"context"
	"slices"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
)

// failingService fails every call with err.
type failingService struct{ err error }

func (f failingService) GetGame(context.Context, domain.GameID) (*domain.GetGameResponse, error) {
	return nil, f.err
}

func (f failingService) GetGames(context.Context, *domain.GetGamesRequest) (*domain.GetGamesResponse, error) {
	return nil, f.err
}

func (f failingService) AddGame(context.Context, *domain.AddGameRequest) (*domain.AddGameResponse, error) {
	return nil, f.err
}

func (f failingService) UpdateGame(context.Context, *domain.UpdateGameRequest) (*domain.UpdateGameResponse, error) {
	return nil, f.err
}

func (f failingService) DeleteGame(context.Context, domain.GameID) (*domain.DeleteGameResponse, error) {
	return nil, f.err
}

func (f failingService) GetGameAttributes(context.Context) (*domain.GameAttributes, error) {
	return nil, f.err
}

type attributesService struct{ failingService }

func (attributesService) GetGameAttributes(context.Context) (*domain.GameAttributes, error) {
	return &domain.GameAttributes{Categories: []string{"Economic", "Party"}, Mechanics: []string{"Cooperative"}}, nil
}

func TestGrpcServer_GetGameAttributes(t *testing.T) {
	response, err := NewGrpcServer(attributesService{}).GetGameAttributes(context.Background(), &pb.GetGameAttributesRequest{})

	if err != nil {
		t.Fatalf("GetGameAttributes: %v", err)
	}
	if !slices.Equal(response.GetCategories(), []string{"Economic", "Party"}) || !slices.Equal(response.GetMechanics(), []string{"Cooperative"}) {
		t.Errorf("response = %v, want the lists of the service", response)
	}
}

func TestGrpcServer_PassesServiceStatusToClient(t *testing.T) {
	ctx := context.Background()

	calls := map[string]func(s *GrpcServer) error{
		"GetGame": func(s *GrpcServer) error { _, err := s.GetGame(ctx, &pb.GetGameRequest{Id: 1}); return err },
		"GetGameAttributes": func(s *GrpcServer) error {
			_, err := s.GetGameAttributes(ctx, &pb.GetGameAttributesRequest{})
			return err
		},
		"GetGames":   func(s *GrpcServer) error { _, err := s.GetGames(ctx, &pb.GetGamesRequest{}); return err },
		"AddGame":    func(s *GrpcServer) error { _, err := s.AddGame(ctx, &pb.AddGameRequest{Name: "Catan"}); return err },
		"UpdateGame": func(s *GrpcServer) error { _, err := s.UpdateGame(ctx, &pb.UpdateGameRequest{Id: 1}); return err },
		"DeleteGame": func(s *GrpcServer) error { _, err := s.DeleteGame(ctx, &pb.DeleteGameRequest{Id: 1}); return err },
	}

	statuses := []codes.Code{
		codes.InvalidArgument, codes.NotFound, codes.AlreadyExists,
		codes.DeadlineExceeded, codes.Canceled, codes.Internal,
	}

	for method, call := range calls {
		for _, code := range statuses {
			t.Run(method+"/"+code.String(), func(t *testing.T) {
				server := NewGrpcServer(failingService{err: status.Error(code, "boom")})

				if got := status.Code(call(server)); got != code {
					t.Errorf("code = %v, want %v", got, code)
				}
			})
		}
	}
}
