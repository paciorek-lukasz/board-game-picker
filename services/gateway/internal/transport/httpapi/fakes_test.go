package httpapi_test

import (
	"context"
	"log/slog"
	"net"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/test/bufconn"

	authpb "github.com/paciorek-lukasz/board-game-picker/proto/auth"
	catalogpb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
	recommendpb "github.com/paciorek-lukasz/board-game-picker/proto/recommendgame"
	userspb "github.com/paciorek-lukasz/board-game-picker/proto/users"
	"github.com/paciorek-lukasz/board-game-picker/services/gateway/internal/transport/httpapi"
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

	OnGetSimilarGames         func(*recommendpb.SimilarGamesRequest) (*recommendpb.SimilarGamesResponse, error)
	OnGetRecommendation       func(*recommendpb.GetRecommendationRequest) (*recommendpb.GetRecommendationResponse, error)
	OnGetBasedOnRatings       func(*recommendpb.BasedOnRatingsRequest) (*recommendpb.BasedOnRatingsResponse, error)
	OnGetRandomGameForTonight func(*recommendpb.GetRandomGameForTonightRequest) (*recommendpb.GetRandomGameForTonightResponse, error)
}

func (fake *fakeRecommendGame) GetRecommendation(_ context.Context, request *recommendpb.GetRecommendationRequest) (*recommendpb.GetRecommendationResponse, error) {
	fake.Calls.Add(1)
	return fake.OnGetRecommendation(request)
}

func (fake *fakeRecommendGame) GetBasedOnRatings(_ context.Context, request *recommendpb.BasedOnRatingsRequest) (*recommendpb.BasedOnRatingsResponse, error) {
	fake.Calls.Add(1)
	return fake.OnGetBasedOnRatings(request)
}

func (fake *fakeRecommendGame) GetRandomGameForTonight(_ context.Context, request *recommendpb.GetRandomGameForTonightRequest) (*recommendpb.GetRandomGameForTonightResponse, error) {
	fake.Calls.Add(1)
	return fake.OnGetRandomGameForTonight(request)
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
	OnSetRole  func(*authpb.SetRoleRequest) (*authpb.SetRoleResponse, error)
}

func (fake *fakeAuth) SetRole(_ context.Context, request *authpb.SetRoleRequest) (*authpb.SetRoleResponse, error) {
	fake.Calls.Add(1)
	return fake.OnSetRole(request)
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

// fakeUsers is the users service in memory.
type fakeUsers struct {
	userspb.UnimplementedUsersServiceServer
	Calls atomic.Int32

	OnGetUsers        func(*userspb.GetUsersRequest) (*userspb.GetUsersResponse, error)
	OnGetUser         func(*userspb.GetUserRequest) (*userspb.GetUserResponse, error)
	OnUpdateUser      func(*userspb.UpdateUserRequest) (*userspb.UpdateUserResponse, error)
	OnGetShelf        func(*userspb.GetShelfRequest) (*userspb.GetShelfResponse, error)
	OnAddToShelf      func(*userspb.AddToShelfRequest) (*userspb.AddToShelfResponse, error)
	OnRemoveFromShelf func(*userspb.RemoveFromShelfRequest) (*userspb.RemoveFromShelfResponse, error)
}

func (fake *fakeUsers) GetUsers(_ context.Context, request *userspb.GetUsersRequest) (*userspb.GetUsersResponse, error) {
	fake.Calls.Add(1)
	return fake.OnGetUsers(request)
}

func (fake *fakeUsers) GetUser(_ context.Context, request *userspb.GetUserRequest) (*userspb.GetUserResponse, error) {
	fake.Calls.Add(1)
	return fake.OnGetUser(request)
}

func (fake *fakeUsers) UpdateUser(_ context.Context, request *userspb.UpdateUserRequest) (*userspb.UpdateUserResponse, error) {
	fake.Calls.Add(1)
	return fake.OnUpdateUser(request)
}

func (fake *fakeUsers) GetShelf(_ context.Context, request *userspb.GetShelfRequest) (*userspb.GetShelfResponse, error) {
	fake.Calls.Add(1)
	return fake.OnGetShelf(request)
}

func (fake *fakeUsers) AddToShelf(_ context.Context, request *userspb.AddToShelfRequest) (*userspb.AddToShelfResponse, error) {
	fake.Calls.Add(1)
	return fake.OnAddToShelf(request)
}

func (fake *fakeUsers) RemoveFromShelf(_ context.Context, request *userspb.RemoveFromShelfRequest) (*userspb.RemoveFromShelfResponse, error) {
	fake.Calls.Add(1)
	return fake.OnRemoveFromShelf(request)
}

// connectToFakeUsers connects to the fake the way the gateway does: only the reads are repeated.
func connectToFakeUsers(t *testing.T, fake *fakeUsers, settings upstream.Settings) userspb.UsersServiceClient {
	t.Helper()
	settings.ReadMethods = upstream.ReadMethodsOf(userspb.UsersService_ServiceDesc, "GetUsers", "GetUser", "GetShelf")
	connection := connectToFake(t, "users", settings, func(grpcServer *grpc.Server) {
		userspb.RegisterUsersServiceServer(grpcServer, fake)
	})
	return userspb.NewUsersServiceClient(connection)
}

// fakeServices are the services a signed-in user's request may reach; unset ones are not connected.
type fakeServices struct {
	Auth          *fakeAuth
	Users         *fakeUsers
	Catalog       *fakeCatalog
	RecommendGame *fakeRecommendGame
}

// startGatewayWithServices serves a gateway connected to the given fakes, which accepts the
// access tokens of the issuer.
func startGatewayWithServices(t *testing.T, issuer tokenIssuer, services fakeServices) *httptest.Server {
	t.Helper()
	options := httpapi.Options{AccessTokenPublicKey: issuer.PublicKey}
	if services.Auth != nil {
		options.Auth = connectToFakeAuth(t, services.Auth, quickUpstreamSettings())
	}
	if services.Users != nil {
		options.Users = connectToFakeUsers(t, services.Users, quickUpstreamSettings())
	}
	if services.Catalog != nil {
		options.Catalog = connectToFakeCatalog(t, services.Catalog, quickUpstreamSettings())
	}
	if services.RecommendGame != nil {
		options.RecommendGame = connectToFakeRecommendGame(t, services.RecommendGame, quickUpstreamSettings())
	}
	return startGateway(t, options)
}

// ownUserOf answers GetUser for the user it is asked about.
func ownUserOf(request *userspb.GetUserRequest) (*userspb.GetUserResponse, error) {
	return &userspb.GetUserResponse{User: userNamed(request.GetId(), "someone")}, nil
}
