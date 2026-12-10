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
}

func (fake *fakeRecommender) GetRandomGameForTonight(_ context.Context, request *domain.RandomGameRequest) (*domain.Game, error) {
	fake.gotRequest = request
	return fake.game, fake.err
}

// startServer runs the real server and interceptors on an in-memory listener.
func startServer(t *testing.T, recommender Recommender) pb.RecommendGameServiceClient {
	t.Helper()

	listener := bufconn.Listen(1 << 16)
	grpcServer := grpc.NewServer(grpc.ChainUnaryInterceptor(UnaryInterceptors(discardLogger)...))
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

// TestServer_RpcsNotWrittenYetAnswerUnimplemented documents what is still missing: these RPCs of
// the contract exist and answer Unimplemented, not a made-up result. Each RPC leaves this test
// when it gets its own tests.
func TestServer_RpcsNotWrittenYetAnswerUnimplemented(t *testing.T) {
	client := startServer(t, &fakeRecommender{})

	calls := map[string]func() error{
		"GetRecommendation": func() error {
			_, err := client.GetRecommendation(context.Background(), &pb.GetRecommendationRequest{})
			return err
		},
		"GetBasedOnRatings": func() error {
			_, err := client.GetBasedOnRatings(context.Background(), &pb.BasedOnRatingsRequest{})
			return err
		},
		"GetSimilarGames": func() error {
			_, err := client.GetSimilarGames(context.Background(), &pb.SimilarGamesRequest{})
			return err
		},
	}

	for name, call := range calls {
		if got := status.Code(call()); got != codes.Unimplemented {
			t.Errorf("%s: code = %v, want Unimplemented", name, got)
		}
	}
}
