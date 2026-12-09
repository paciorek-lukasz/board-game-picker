package rpc

import (
	"context"
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	pb "github.com/paciorek-lukasz/board-game-picker/proto/recommendgame"
)

// TestServer_RpcsNotWrittenYetAnswerUnimplemented documents the state of the skeleton: every RPC
// of the contract exists and answers Unimplemented, not a made-up result. Each RPC leaves this
// test when it gets its own tests.
func TestServer_RpcsNotWrittenYetAnswerUnimplemented(t *testing.T) {
	listener := bufconn.Listen(1 << 16)
	grpcServer := grpc.NewServer(grpc.ChainUnaryInterceptor(UnaryInterceptors(discardLogger)...))
	pb.RegisterRecommendGameServiceServer(grpcServer, NewGrpcServer())
	go func() { _ = grpcServer.Serve(listener) }()
	t.Cleanup(grpcServer.Stop)

	connection, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	client := pb.NewRecommendGameServiceClient(connection)

	calls := map[string]func() error{
		"GetRecommendation": func() error {
			_, err := client.GetRecommendation(context.Background(), &pb.GetRecommendationRequest{})
			return err
		},
		"GetRandomGameForTonight": func() error {
			_, err := client.GetRandomGameForTonight(context.Background(), &pb.GetRandomGameForTonightRequest{})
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
