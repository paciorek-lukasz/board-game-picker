package rpc

import (
	"context"
	"net"
	"reflect"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"

	pb "github.com/paciorek-lukasz/board-game-picker/proto/recommendgame"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
)

type fakeRecommender struct {
	game *domain.Game
	err  error

	gotRequest *domain.RandomGameRequest

	recommended       []domain.Game
	gotRecommendation *domain.RecommendationRequest

	similar   []domain.Game
	gotGameID int64

	basedOnRatings    []domain.Game
	gotBasedOnRatings *domain.BasedOnRatingsRequest
}

func (fake *fakeRecommender) GetBasedOnRatings(_ context.Context, request *domain.BasedOnRatingsRequest) ([]domain.Game, error) {
	fake.gotBasedOnRatings = request
	return fake.basedOnRatings, fake.err
}

func (fake *fakeRecommender) GetSimilarGames(_ context.Context, gameID int64) ([]domain.Game, error) {
	fake.gotGameID = gameID
	return fake.similar, fake.err
}

func (fake *fakeRecommender) GetRecommendation(_ context.Context, request *domain.RecommendationRequest) ([]domain.Game, error) {
	fake.gotRecommendation = request
	return fake.recommended, fake.err
}

func (fake *fakeRecommender) GetRandomGameForTonight(_ context.Context, request *domain.RandomGameRequest) (*domain.Game, error) {
	fake.gotRequest = request
	return fake.game, fake.err
}

// startServer runs the real server and interceptors on an in-memory listener.
func startServer(t *testing.T, recommender Recommender) pb.RecommendGameServiceClient {
	t.Helper()

	listener := bufconn.Listen(1 << 16)
	grpcServer := grpc.NewServer(grpc.ChainUnaryInterceptor(UnaryInterceptors(discardLogger, 10)...))
	pb.RegisterRecommendGameServiceServer(grpcServer, NewGrpcServer(recommender))
	go func() { _ = grpcServer.Serve(listener) }()
	t.Cleanup(grpcServer.Stop)

	connection, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close() })

	return pb.NewRecommendGameServiceClient(connection)
}

func TestServer_GetRandomGameForTonight(t *testing.T) {
	recommender := &fakeRecommender{game: &domain.Game{ID: 5, Name: "Azul"}}
	client := startServer(t, recommender)

	response, err := client.GetRandomGameForTonight(context.Background(),
		&pb.GetRandomGameForTonightRequest{UserId: 3, PlayersCount: proto.Int32(4)})

	if err != nil || response.GetGame().GetId() != 5 || response.GetGame().GetName() != "Azul" {
		t.Errorf("got (%v, %v), want the game Azul", response, err)
	}
	want := &domain.RandomGameRequest{UserID: 3, PlayersCount: proto.Int32(4)}
	if !reflect.DeepEqual(recommender.gotRequest, want) {
		t.Errorf("service got %+v, want %+v", recommender.gotRequest, want)
	}
}

func TestServer_GetRandomGameForTonight_PassesTheStatusAndDetailsOn(t *testing.T) {
	withDetails, err := status.New(codes.NotFound, "no owned games on the shelf").
		WithDetails(&errdetails.ErrorInfo{Reason: "NO_OWNED_GAMES"})
	if err != nil {
		t.Fatal(err)
	}
	client := startServer(t, &fakeRecommender{err: withDetails.Err()})

	_, err = client.GetRandomGameForTonight(context.Background(), &pb.GetRandomGameForTonightRequest{UserId: 3})

	got := status.Convert(err)
	if got.Code() != codes.NotFound || got.Message() != "no owned games on the shelf" || len(got.Details()) != 1 {
		t.Errorf("status = %v %q with %d details, want NotFound with its message and detail", got.Code(), got.Message(), len(got.Details()))
	}
}

func TestServer_GetRecommendation(t *testing.T) {
	recommender := &fakeRecommender{recommended: []domain.Game{{ID: 2, Name: "Brass"}, {ID: 1, Name: "Azul"}}}
	client := startServer(t, recommender)

	response, err := client.GetRecommendation(context.Background(), &pb.GetRecommendationRequest{
		UserId: 3, Criteria: &pb.Criteria{PlayersCount: proto.Int32(4)},
	})

	if err != nil || len(response.GetGames()) != 2 || response.GetGames()[0].GetName() != "Brass" || response.GetGames()[1].GetId() != 1 {
		t.Errorf("got (%v, %v), want Brass then Azul", response, err)
	}
	want := &domain.RecommendationRequest{UserID: 3, PlayersCount: proto.Int32(4)}
	if !reflect.DeepEqual(recommender.gotRecommendation, want) {
		t.Errorf("service got %+v, want %+v", recommender.gotRecommendation, want)
	}
}

func TestServer_GetRecommendation_PassesTheStatusOn(t *testing.T) {
	client := startServer(t, &fakeRecommender{err: status.Error(codes.NotFound, "user not found")})

	_, err := client.GetRecommendation(context.Background(), &pb.GetRecommendationRequest{UserId: 3})

	if got := status.Convert(err); got.Code() != codes.NotFound || got.Message() != "user not found" {
		t.Errorf("status = %v %q, want NotFound", got.Code(), got.Message())
	}
}

func TestServer_GetSimilarGames(t *testing.T) {
	recommender := &fakeRecommender{similar: []domain.Game{{ID: 2, Name: "Brass"}, {ID: 1, Name: "Azul"}}}
	client := startServer(t, recommender)

	response, err := client.GetSimilarGames(context.Background(), &pb.SimilarGamesRequest{GameId: 7})

	if err != nil || len(response.GetGames()) != 2 || response.GetGames()[0].GetName() != "Brass" || recommender.gotGameID != 7 {
		t.Errorf("got (%v, %v) for game %d, want Brass then Azul for game 7", response, err, recommender.gotGameID)
	}
}

func TestServer_GetSimilarGames_PassesTheStatusOn(t *testing.T) {
	client := startServer(t, &fakeRecommender{err: status.Error(codes.NotFound, "game not found")})

	_, err := client.GetSimilarGames(context.Background(), &pb.SimilarGamesRequest{GameId: 7})

	if got := status.Convert(err); got.Code() != codes.NotFound || got.Message() != "game not found" {
		t.Errorf("status = %v %q, want NotFound", got.Code(), got.Message())
	}
}

func TestServer_GetBasedOnRatings(t *testing.T) {
	recommender := &fakeRecommender{basedOnRatings: []domain.Game{{ID: 2, Name: "Brass"}}}
	client := startServer(t, recommender)
	minRating := int32(8)

	response, err := client.GetBasedOnRatings(context.Background(), &pb.BasedOnRatingsRequest{UserId: 7, MinRating: &minRating})

	if err != nil || len(response.GetGames()) != 1 || response.GetGames()[0].GetName() != "Brass" {
		t.Fatalf("got (%v, %v), want Brass", response, err)
	}
	want := &domain.BasedOnRatingsRequest{UserID: 7, MinRating: &minRating}
	if !reflect.DeepEqual(recommender.gotBasedOnRatings, want) {
		t.Errorf("request = %+v, want %+v", recommender.gotBasedOnRatings, want)
	}

	// an unset min_rating stays unset
	if _, err := client.GetBasedOnRatings(context.Background(), &pb.BasedOnRatingsRequest{UserId: 7}); err != nil ||
		recommender.gotBasedOnRatings.MinRating != nil {
		t.Errorf("min_rating = %v (%v), want unset", recommender.gotBasedOnRatings.MinRating, err)
	}
}

func TestServer_GetBasedOnRatings_PassesTheStatusOn(t *testing.T) {
	client := startServer(t, &fakeRecommender{err: status.Error(codes.FailedPrecondition, "rate 2 more games")})

	_, err := client.GetBasedOnRatings(context.Background(), &pb.BasedOnRatingsRequest{UserId: 7})

	if got := status.Convert(err); got.Code() != codes.FailedPrecondition || got.Message() != "rate 2 more games" {
		t.Errorf("status = %v %q, want FailedPrecondition", got.Code(), got.Message())
	}
}
