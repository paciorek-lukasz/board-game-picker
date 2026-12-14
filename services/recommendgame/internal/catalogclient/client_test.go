package catalogclient

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sony/gobreaker/v2"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	pb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/resilience"
)

// fakeCatalog is an in-memory catalog server: every GetGames call is counted, remembered and
// answered by getGamesFunc.
type fakeCatalog struct {
	pb.UnimplementedCatalogServiceServer

	getGamesFunc      func(ctx context.Context, callNumber int32) (*pb.GetGamesResponse, error)
	callCount         atomic.Int32
	getAttributesFunc func(callNumber int32) (*pb.GetGameAttributesResponse, error)

	mutex       sync.Mutex
	lastRequest *pb.GetGamesRequest
}

func (fake *fakeCatalog) GetGames(ctx context.Context, request *pb.GetGamesRequest) (*pb.GetGamesResponse, error) {
	fake.mutex.Lock()
	fake.lastRequest = request
	fake.mutex.Unlock()

	return fake.getGamesFunc(ctx, fake.callCount.Add(1))
}

func (fake *fakeCatalog) receivedRequest() *pb.GetGamesRequest {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	return fake.lastRequest
}

func onePage() (*pb.GetGamesResponse, error) {
	return &pb.GetGamesResponse{Total: 1, Games: []*pb.Game{{Id: 1, Name: "Catan"}}}, nil
}

// startFakeCatalog serves the fake on an in-memory listener and returns a client connected
// to it. The settings are the fast ones used in tests unless the caller changes them.
func startFakeCatalog(t *testing.T, fake *fakeCatalog, adjustSettings func(*Settings)) *Client {
	t.Helper()

	listener := bufconn.Listen(1 << 16)
	server := grpc.NewServer()
	pb.RegisterCatalogServiceServer(server, fake)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)

	settings := Settings{
		Address: "passthrough:///bufnet",
		Timeout: 500 * time.Millisecond,
		Breaker: resilience.BreakerSettings{MinRequests: 3, FailureRatio: 0.5, Window: time.Minute, OpenTimeout: 150 * time.Millisecond},
	}
	if adjustSettings != nil {
		adjustSettings(&settings)
	}

	client, err := New(settings, slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil)),
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	return client
}

func TestClient_GetGames_SendsTheQueryAsFilters(t *testing.T) {
	tests := []struct {
		name  string
		query domain.GameQuery
		want  *pb.GetGamesRequest
	}{
		{
			name:  "empty query sets no condition",
			query: domain.GameQuery{},
			want:  &pb.GetGamesRequest{},
		},
		{
			name: "every field",
			query: domain.GameQuery{
				IDs: []int64{3, 1}, Types: []string{"boardgame"}, MinPlayers: 2, MaxPlayers: 4, PlayingTimeMax: 60,
				MinAge: 10, MinBayesAverage: 6.5, Sort: domain.GameSortBestRated, Limit: 500, Offset: 1000,
			},
			want: &pb.GetGamesRequest{
				Ids: []int64{3, 1}, Types: []string{"boardgame"}, MinPlayers: ptr(int32(2)), MaxPlayers: ptr(int32(4)),
				PlayingTimeMax: ptr(int32(60)), MinAge: ptr(int32(10)), MinBayesAverage: ptr(6.5),
				SortBy: pb.SortBy_SORT_BY_BAYES_AVERAGE, SortOrder: pb.SortOrder_SORT_ORDER_DESC, Limit: 500, Offset: 1000,
			},
		},
		{
			name:  "default sort leaves the order to the catalog",
			query: domain.GameQuery{Sort: domain.GameSortDefault, Limit: 10},
			want:  &pb.GetGamesRequest{Limit: 10},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeCatalog{getGamesFunc: func(context.Context, int32) (*pb.GetGamesResponse, error) { return onePage() }}
			client := startFakeCatalog(t, fake, nil)

			if _, _, err := client.GetGames(context.Background(), tt.query); err != nil {
				t.Fatalf("GetGames: %v", err)
			}

			got := fake.receivedRequest()
			if !requestsEqual(got, tt.want) {
				t.Errorf("catalog received %v, want %v", got, tt.want)
			}
		})
	}
}

func TestClient_GetGames_MapsTheAnswer(t *testing.T) {
	fake := &fakeCatalog{getGamesFunc: func(context.Context, int32) (*pb.GetGamesResponse, error) {
		return &pb.GetGamesResponse{Total: 40, Games: []*pb.Game{{
			Id: 7, Type: "boardgame", Name: "Brass", Description: "d", YearPublished: ptr(int32(2018)),
			MinPlayers: ptr(int32(2)), MaxPlayers: ptr(int32(4)), PlayingTime: ptr(int32(60)), MinPlayTime: ptr(int32(45)),
			MaxPlayTime: ptr(int32(75)), MinAge: ptr(int32(14)), Mechanics: []string{"Auction"}, Categories: []string{"Economic"},
			Expansions: []string{"Extra"},
			Stats:      &pb.Stats{UsersRated: 100, Average: 8, BayesAverage: 7.9, StdDev: 1.2, Median: 8, Owned: 50},
			Subranks:   []*pb.Subrank{{Name: "strategic", Value: 3}},
		}, {Id: 8, Name: "Nothing known"}}}, nil
	}}
	client := startFakeCatalog(t, fake, nil)

	games, total, err := client.GetGames(context.Background(), domain.GameQuery{})

	if err != nil || total != 40 {
		t.Fatalf("GetGames = (_, %d, %v), want total 40 and no error", total, err)
	}
	want := []domain.Game{
		{
			ID: 7, Type: "boardgame", Name: "Brass", Description: "d", YearPublished: 2018, MinPlayers: 2, MaxPlayers: 4,
			PlayingTime: 60, MinPlayTime: 45, MaxPlayTime: 75, MinAge: 14, Mechanics: []string{"Auction"},
			Categories: []string{"Economic"}, Expansions: []string{"Extra"},
			Stats:    domain.GameStats{UsersRated: 100, Average: 8, BayesAverage: 7.9, StdDev: 1.2, Median: 8, Owned: 50},
			Subranks: []domain.Subrank{{Name: "strategic", Value: 3}},
		},
		{ID: 8, Name: "Nothing known"},
	}
	if !reflect.DeepEqual(games, want) {
		t.Errorf("games = %+v, want %+v", games, want)
	}
}

func TestClient_GetGames_RetriesATransientFailure(t *testing.T) {
	fake := &fakeCatalog{getGamesFunc: func(_ context.Context, callNumber int32) (*pb.GetGamesResponse, error) {
		if callNumber == 1 {
			return nil, status.Error(codes.Unavailable, "restarting")
		}
		return onePage()
	}}
	client := startFakeCatalog(t, fake, nil)

	games, _, err := client.GetGames(context.Background(), domain.GameQuery{})

	if err != nil || len(games) != 1 {
		t.Errorf("GetGames = (%v, _, %v), want one game after the retry", games, err)
	}
	if fake.callCount.Load() != 2 {
		t.Errorf("catalog received %d calls, want 2", fake.callCount.Load())
	}
}

func TestClient_GetGames_GivesUpAfterThreeAttempts(t *testing.T) {
	fake := &fakeCatalog{getGamesFunc: func(context.Context, int32) (*pb.GetGamesResponse, error) {
		return nil, status.Error(codes.Unavailable, "down")
	}}
	client := startFakeCatalog(t, fake, nil)

	_, _, err := client.GetGames(context.Background(), domain.GameQuery{})

	if !errors.Is(err, domain.ErrCatalogUnavailable) {
		t.Errorf("err = %v, want it marked as an outage of the catalog", err)
	}
	if fake.callCount.Load() != 3 {
		t.Errorf("catalog received %d calls, want 3 attempts", fake.callCount.Load())
	}
}

func TestClient_GetGames_DoesNotRetryOtherFailures(t *testing.T) {
	for _, code := range []codes.Code{codes.InvalidArgument, codes.Internal, codes.PermissionDenied} {
		fake := &fakeCatalog{getGamesFunc: func(context.Context, int32) (*pb.GetGamesResponse, error) {
			return nil, status.Error(code, "no")
		}}
		client := startFakeCatalog(t, fake, nil)

		_, _, err := client.GetGames(context.Background(), domain.GameQuery{})

		if err == nil || fake.callCount.Load() != 1 {
			t.Errorf("%v: err = %v, calls = %d, want an error after exactly one call", code, err, fake.callCount.Load())
		}
		// the catalog answered, so this is not an outage: waiting will not help
		if errors.Is(err, domain.ErrCatalogUnavailable) {
			t.Errorf("%v: the error is marked as an outage of the catalog, want it left unmarked", code)
		}
		if status.Code(err) != code {
			t.Errorf("%v: the status code of the answer got lost: %v", code, err)
		}
	}
}

func TestClient_GetGames_StopsWaitingAfterTheTimeout(t *testing.T) {
	fake := &fakeCatalog{getGamesFunc: func(ctx context.Context, _ int32) (*pb.GetGamesResponse, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	client := startFakeCatalog(t, fake, func(settings *Settings) { settings.Timeout = 100 * time.Millisecond })

	started := time.Now()
	_, _, err := client.GetGames(context.Background(), domain.GameQuery{})

	if !errors.Is(err, domain.ErrCatalogUnavailable) {
		t.Errorf("err = %v, want it marked as an outage of the catalog", err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Errorf("the call took %v, want it to end around the 100ms timeout", elapsed)
	}
}

func TestClient_CircuitBreaker_OpensAfterRepeatedFailuresAndFailsFast(t *testing.T) {
	fake := &fakeCatalog{getGamesFunc: func(context.Context, int32) (*pb.GetGamesResponse, error) {
		return nil, status.Error(codes.Unavailable, "down")
	}}
	client := startFakeCatalog(t, fake, nil)

	for range 3 { // MinRequests = 3 failed calls trip the breaker
		_, _, _ = client.GetGames(context.Background(), domain.GameQuery{})
	}
	callsBeforeOpenCall := fake.callCount.Load()
	_, _, err := client.GetGames(context.Background(), domain.GameQuery{})

	if !errors.Is(err, gobreaker.ErrOpenState) || !errors.Is(err, domain.ErrCatalogUnavailable) {
		t.Errorf("err = %v, want the open breaker, marked as an outage of the catalog", err)
	}
	if fake.callCount.Load() != callsBeforeOpenCall {
		t.Errorf("the open breaker still reached the catalog")
	}
}

func TestClient_NewWithTLS_DoesNotTalkPlaintext(t *testing.T) {
	fake := &fakeCatalog{getGamesFunc: func(context.Context, int32) (*pb.GetGamesResponse, error) { return onePage() }}
	listener := bufconn.Listen(1 << 16)
	server := grpc.NewServer()
	pb.RegisterCatalogServiceServer(server, fake)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)

	client, err := New(Settings{Address: "passthrough:///bufnet", Timeout: 300 * time.Millisecond, UseTLS: true,
		Breaker: resilience.BreakerSettings{MinRequests: 3, FailureRatio: 0.5, Window: time.Minute, OpenTimeout: time.Second}},
		slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil)),
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer client.Close()

	if _, _, err := client.GetGames(context.Background(), domain.GameQuery{}); err == nil {
		t.Errorf("a TLS client reached a plaintext server, want a failed handshake")
	}
	if fake.callCount.Load() != 0 {
		t.Errorf("the plaintext server handled a call from a TLS client")
	}
}

func ptr[T any](value T) *T { return &value }

// requestsEqual compares the fields the client sets; protobuf messages must not be compared
// with reflect.DeepEqual because of their internal state.
func requestsEqual(got, want *pb.GetGamesRequest) bool {
	return reflect.DeepEqual(got.GetIds(), want.GetIds()) &&
		reflect.DeepEqual(got.GetTypes(), want.GetTypes()) &&
		reflect.DeepEqual(got.MinPlayers, want.MinPlayers) &&
		reflect.DeepEqual(got.MaxPlayers, want.MaxPlayers) &&
		reflect.DeepEqual(got.PlayingTimeMax, want.PlayingTimeMax) &&
		reflect.DeepEqual(got.MinAge, want.MinAge) &&
		reflect.DeepEqual(got.MinBayesAverage, want.MinBayesAverage) &&
		reflect.DeepEqual(got.GetCategories(), want.GetCategories()) &&
		got.GetSortBy() == want.GetSortBy() && got.GetSortOrder() == want.GetSortOrder() &&
		got.GetLimit() == want.GetLimit() && got.GetOffset() == want.GetOffset() &&
		got.GetMinUsersRated() == want.GetMinUsersRated() && len(got.GetMechanics()) == len(want.GetMechanics()) &&
		got.GetNameContains() == want.GetNameContains()
}

func (fake *fakeCatalog) GetGameAttributes(context.Context, *pb.GetGameAttributesRequest) (*pb.GetGameAttributesResponse, error) {
	return fake.getAttributesFunc(fake.callCount.Add(1))
}

func TestClient_GetGameAttributes_MapsTheAnswerAfterARetry(t *testing.T) {
	fake := &fakeCatalog{getAttributesFunc: func(callNumber int32) (*pb.GetGameAttributesResponse, error) {
		if callNumber == 1 {
			return nil, status.Error(codes.Unavailable, "restarting")
		}
		return &pb.GetGameAttributesResponse{Categories: []string{"Economic"}, Mechanics: []string{"Cooperative"}}, nil
	}}
	client := startFakeCatalog(t, fake, nil)

	got, err := client.GetGameAttributes(context.Background())

	want := domain.GameAttributes{Categories: []string{"Economic"}, Mechanics: []string{"Cooperative"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("GetGameAttributes = (%+v, %v), want (%+v, nil)", got, err, want)
	}
	if fake.callCount.Load() != 2 {
		t.Errorf("catalog received %d calls, want 2", fake.callCount.Load())
	}
}

func TestClient_GetGameAttributes_Failures(t *testing.T) {
	for code, wantOutage := range map[codes.Code]bool{codes.Unavailable: true, codes.Internal: false} {
		fake := &fakeCatalog{getAttributesFunc: func(int32) (*pb.GetGameAttributesResponse, error) {
			return nil, status.Error(code, "no")
		}}
		client := startFakeCatalog(t, fake, nil)

		_, err := client.GetGameAttributes(context.Background())

		if err == nil || errors.Is(err, domain.ErrCatalogUnavailable) != wantOutage {
			t.Errorf("%v: err = %v, want outage = %v", code, err, wantOutage)
		}
	}
}

// A service that rejects a call because it has too many in flight is busy for a moment: the
// call is repeated, and if it stays busy it counts as not available.
func TestClient_ABusyCatalogIsRetriedAndCountsAsUnavailable(t *testing.T) {
	fake := &fakeCatalog{getGamesFunc: func(context.Context, int32) (*pb.GetGamesResponse, error) {
		return nil, status.Error(codes.ResourceExhausted, "busy")
	}}
	client := startFakeCatalog(t, fake, nil)

	_, _, err := client.GetGames(context.Background(), domain.GameQuery{})

	if !errors.Is(err, domain.ErrCatalogUnavailable) {
		t.Errorf("err = %v, want it marked as an outage", err)
	}
	if calls := fake.callCount.Load(); calls != 3 {
		t.Errorf("%d calls, want 3 attempts", calls)
	}
}

// The breaker is for a service that cannot answer. One that sheds load is working, and shutting
// it out for the open timeout would turn a short peak into an outage.
func TestClient_CircuitBreaker_ABusyCatalogDoesNotOpenIt(t *testing.T) {
	fake := &fakeCatalog{getGamesFunc: func(context.Context, int32) (*pb.GetGamesResponse, error) {
		return nil, status.Error(codes.ResourceExhausted, "busy")
	}}
	client := startFakeCatalog(t, fake, nil)

	for range 5 {
		_, _, err := client.GetGames(context.Background(), domain.GameQuery{})
		if errors.Is(err, gobreaker.ErrOpenState) {
			t.Fatal("the breaker opened on a busy service")
		}
	}
}
