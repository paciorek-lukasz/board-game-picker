package httpapi_test

import (
	"context"
	"log/slog"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/test/bufconn"

	authpb "github.com/paciorek-lukasz/board-game-picker/proto/auth"
	catalogpb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
	recommendpb "github.com/paciorek-lukasz/board-game-picker/proto/recommendgame"
	"github.com/paciorek-lukasz/board-game-picker/services/gateway/internal/upstream"
)

// fakeCatalog is a catalog service in memory. A test sets the function of the call it needs;
// the others answer Unimplemented. Calls counts every call that reached the service.
type fakeCatalog struct {
	catalogpb.UnimplementedCatalogServiceServer
	Calls atomic.Int32

	OnGetGames          func(*catalogpb.GetGamesRequest) (*catalogpb.GetGamesResponse, error)
	OnGetGame           func(*catalogpb.GetGameRequest) (*catalogpb.GetGameResponse, error)
	OnGetGameAttributes func() (*catalogpb.GetGameAttributesResponse, error)
}

func (fake *fakeCatalog) GetGames(_ context.Context, request *catalogpb.GetGamesRequest) (*catalogpb.GetGamesResponse, error) {
	fake.Calls.Add(1)
	return fake.OnGetGames(request)
}

func (fake *fakeCatalog) GetGame(_ context.Context, request *catalogpb.GetGameRequest) (*catalogpb.GetGameResponse, error) {
	fake.Calls.Add(1)
	return fake.OnGetGame(request)
}

func (fake *fakeCatalog) GetGameAttributes(context.Context, *catalogpb.GetGameAttributesRequest) (*catalogpb.GetGameAttributesResponse, error) {
	fake.Calls.Add(1)
	return fake.OnGetGameAttributes()
}

// fakeRecommendGame is the recommendgame service in memory.
type fakeRecommendGame struct {
	recommendpb.UnimplementedRecommendGameServiceServer
	Calls atomic.Int32

	OnGetSimilarGames func(*recommendpb.SimilarGamesRequest) (*recommendpb.SimilarGamesResponse, error)
}

func (fake *fakeRecommendGame) GetSimilarGames(_ context.Context, request *recommendpb.SimilarGamesRequest) (*recommendpb.SimilarGamesResponse, error) {
	fake.Calls.Add(1)
	return fake.OnGetSimilarGames(request)
}

// quickUpstreamSettings are the settings of the connections to the fake services: short times, so
// that tests of timeouts and of the circuit breaker do not wait.
func quickUpstreamSettings() upstream.Settings {
	return upstream.Settings{
		CallTimeout: 2 * time.Second,
		Breaker: upstream.BreakerSettings{
			MinRequests: 5, FailureRatio: 0.6, Window: time.Minute, OpenTimeout: 30 * time.Second,
		},
	}
}

// connectToFake serves the registered service on an in-memory listener and returns a connection
// to it made the way the gateway makes its own, with the timeout, retries and breaker.
func connectToFake(t *testing.T, serviceName string, settings upstream.Settings,
	register func(grpcServer *grpc.Server)) *grpc.ClientConn {
	t.Helper()
	listener := bufconn.Listen(1 << 20)
	grpcServer := grpc.NewServer()
	register(grpcServer)
	go func() { _ = grpcServer.Serve(listener) }()
	t.Cleanup(grpcServer.Stop)

	settings.Address = "passthrough:///" + serviceName
	connection, err := upstream.Dial(serviceName, settings, slog.New(slog.DiscardHandler),
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { connection.Close() })
	return connection
}

func connectToFakeCatalog(t *testing.T, fake *fakeCatalog, settings upstream.Settings) catalogpb.CatalogServiceClient {
	t.Helper()
	settings.ReadMethods = upstream.ReadMethodsOf(catalogpb.CatalogService_ServiceDesc, "GetGames", "GetGame", "GetGameAttributes")
	connection := connectToFake(t, "catalog", settings, func(grpcServer *grpc.Server) {
		catalogpb.RegisterCatalogServiceServer(grpcServer, fake)
	})
	return catalogpb.NewCatalogServiceClient(connection)
}

func connectToFakeRecommendGame(t *testing.T, fake *fakeRecommendGame, settings upstream.Settings) recommendpb.RecommendGameServiceClient {
	t.Helper()
	settings.ReadMethods = upstream.ReadMethodsOf(recommendpb.RecommendGameService_ServiceDesc,
		"GetRecommendation", "GetRandomGameForTonight", "GetBasedOnRatings", "GetSimilarGames")
	connection := connectToFake(t, "recommendgame", settings, func(grpcServer *grpc.Server) {
		recommendpb.RegisterRecommendGameServiceServer(grpcServer, fake)
	})
	return recommendpb.NewRecommendGameServiceClient(connection)
}

// fakeAuth is the auth service in memory.
type fakeAuth struct {
	authpb.UnimplementedAuthServiceServer
	Calls atomic.Int32

	OnRegister func(*authpb.RegisterRequest) (*authpb.RegisterResponse, error)
	OnLogin    func(*authpb.LoginRequest) (*authpb.LoginResponse, error)
	OnRefresh  func(*authpb.RefreshRequest) (*authpb.RefreshResponse, error)
	OnLogout   func(*authpb.LogoutRequest) (*authpb.LogoutResponse, error)
}

func (fake *fakeAuth) Register(_ context.Context, request *authpb.RegisterRequest) (*authpb.RegisterResponse, error) {
	fake.Calls.Add(1)
	return fake.OnRegister(request)
}

func (fake *fakeAuth) Login(_ context.Context, request *authpb.LoginRequest) (*authpb.LoginResponse, error) {
	fake.Calls.Add(1)
	return fake.OnLogin(request)
}

func (fake *fakeAuth) Refresh(_ context.Context, request *authpb.RefreshRequest) (*authpb.RefreshResponse, error) {
	fake.Calls.Add(1)
	return fake.OnRefresh(request)
}

func (fake *fakeAuth) Logout(_ context.Context, request *authpb.LogoutRequest) (*authpb.LogoutResponse, error) {
	fake.Calls.Add(1)
	return fake.OnLogout(request)
}

// connectToFakeAuth connects to the fake the way the gateway does. No call of auth is repeated:
// they change data (ADR 0004).
func connectToFakeAuth(t *testing.T, fake *fakeAuth, settings upstream.Settings) authpb.AuthServiceClient {
	t.Helper()
	connection := connectToFake(t, "auth", settings, func(grpcServer *grpc.Server) {
		authpb.RegisterAuthServiceServer(grpcServer, fake)
	})
	return authpb.NewAuthServiceClient(connection)
}
