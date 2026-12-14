package catalogclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"strings"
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
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
)

// fakeCatalog is an in-memory catalog server: every GetGame call is counted and answered by
// getGameFunc.
type fakeCatalog struct {
	pb.UnimplementedCatalogServiceServer

	getGameFunc func(ctx context.Context, callNumber int32) (*pb.GetGameResponse, error)
	callCount   atomic.Int32
}

func (fake *fakeCatalog) GetGame(ctx context.Context, _ *pb.GetGameRequest) (*pb.GetGameResponse, error) {
	callNumber := fake.callCount.Add(1)
	return fake.getGameFunc(ctx, callNumber)
}

func gameFound() (*pb.GetGameResponse, error) { return &pb.GetGameResponse{Game: &pb.Game{Id: 1}}, nil }

// startFakeCatalog serves the fake on an in-memory listener and returns a client connected
// to it. The settings are the fast ones used in tests unless the caller changes them.
func startFakeCatalog(t *testing.T, fake *fakeCatalog, adjustSettings func(*Settings)) (*Client, *bytes.Buffer) {
	t.Helper()

	listener := bufconn.Listen(1 << 16)
	server := grpc.NewServer()
	pb.RegisterCatalogServiceServer(server, fake)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)

	settings := Settings{
		Address: "passthrough:///bufnet",
		Timeout: 500 * time.Millisecond,
		Breaker: BreakerSettings{MinRequests: 3, FailureRatio: 0.5, Window: time.Minute, OpenTimeout: 150 * time.Millisecond},
	}
	if adjustSettings != nil {
		adjustSettings(&settings)
	}

	var logs bytes.Buffer
	client, err := New(settings, slog.New(slog.NewJSONHandler(&logs, nil)),
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	return client, &logs
}

func TestClient_GameExists_AnswersFromTheCatalog(t *testing.T) {
	tests := []struct {
		name       string
		response   func() (*pb.GetGameResponse, error)
		wantExists bool
	}{
		{"the game exists", gameFound, true},
		{"the game does not exist", func() (*pb.GetGameResponse, error) { return nil, status.Error(codes.NotFound, "no such game") }, false},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			fake := &fakeCatalog{getGameFunc: func(context.Context, int32) (*pb.GetGameResponse, error) { return testCase.response() }}
			client, _ := startFakeCatalog(t, fake, nil)

			got, err := client.GameExists(context.Background(), 1)

			if err != nil || got != testCase.wantExists {
				t.Errorf("GameExists = (%v, %v), want (%v, nil)", got, err, testCase.wantExists)
			}
			if fake.callCount.Load() != 1 {
				t.Errorf("catalog received %d calls, want 1 (answers must not be retried)", fake.callCount.Load())
			}
		})
	}
}

func TestClient_GameExists_RetriesATransientFailure(t *testing.T) {
	fake := &fakeCatalog{getGameFunc: func(_ context.Context, callNumber int32) (*pb.GetGameResponse, error) {
		if callNumber == 1 {
			return nil, status.Error(codes.Unavailable, "restarting")
		}
		return gameFound()
	}}
	client, _ := startFakeCatalog(t, fake, nil)

	got, err := client.GameExists(context.Background(), 1)

	if err != nil || !got {
		t.Errorf("GameExists = (%v, %v), want (true, nil) after the retry", got, err)
	}
	if fake.callCount.Load() != 2 {
		t.Errorf("catalog received %d calls, want 2", fake.callCount.Load())
	}
}

func TestClient_GameExists_GivesUpAfterThreeAttempts(t *testing.T) {
	fake := &fakeCatalog{getGameFunc: func(context.Context, int32) (*pb.GetGameResponse, error) {
		return nil, status.Error(codes.Unavailable, "down")
	}}
	client, _ := startFakeCatalog(t, fake, nil)

	_, err := client.GameExists(context.Background(), 1)

	if got := status.Code(err); got != codes.Unavailable || !errors.Is(err, domain.ErrGameCatalogUnavailable) {
		t.Errorf("err = %v (code %v), want an Unavailable status that is marked as an outage of the catalog", err, got)
	}
	if fake.callCount.Load() != 3 {
		t.Errorf("catalog received %d calls, want 3 attempts", fake.callCount.Load())
	}
}

func TestClient_GameExists_DoesNotRetryOtherFailures(t *testing.T) {
	for _, code := range []codes.Code{codes.InvalidArgument, codes.Internal, codes.PermissionDenied} {
		fake := &fakeCatalog{getGameFunc: func(context.Context, int32) (*pb.GetGameResponse, error) {
			return nil, status.Error(code, "no")
		}}
		client, _ := startFakeCatalog(t, fake, nil)

		_, err := client.GameExists(context.Background(), 1)

		if err == nil || fake.callCount.Load() != 1 {
			t.Errorf("%v: err = %v, calls = %d, want an error after exactly one call", code, err, fake.callCount.Load())
		}
		// the catalog answered, so this is not an outage: waiting will not help
		if errors.Is(err, domain.ErrGameCatalogUnavailable) {
			t.Errorf("%v: the error is marked as an outage of the catalog, want it left unmarked", code)
		}
	}
}

func TestClient_GameExists_StopsWaitingAfterTheTimeout(t *testing.T) {
	fake := &fakeCatalog{getGameFunc: func(ctx context.Context, _ int32) (*pb.GetGameResponse, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	client, _ := startFakeCatalog(t, fake, func(settings *Settings) { settings.Timeout = 100 * time.Millisecond })

	started := time.Now()
	_, err := client.GameExists(context.Background(), 1)

	if got := status.Code(err); got != codes.DeadlineExceeded || !errors.Is(err, domain.ErrGameCatalogUnavailable) {
		t.Errorf("err = %v (code %v), want DeadlineExceeded that is marked as an outage of the catalog", err, got)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Errorf("the call took %v, want it to end around the 100ms timeout", elapsed)
	}
}

func TestClient_CircuitBreaker_OpensAfterRepeatedFailuresAndFailsFast(t *testing.T) {
	fake := &fakeCatalog{getGameFunc: func(context.Context, int32) (*pb.GetGameResponse, error) {
		return nil, status.Error(codes.Unavailable, "down")
	}}
	client, _ := startFakeCatalog(t, fake, nil)

	for call := 0; call < 3; call++ { // MinRequests = 3 failed calls trip the breaker
		_, _ = client.GameExists(context.Background(), 1)
	}
	callsBeforeOpenCall := fake.callCount.Load()
	_, err := client.GameExists(context.Background(), 1)

	if !errors.Is(err, gobreaker.ErrOpenState) || !errors.Is(err, domain.ErrGameCatalogUnavailable) {
		t.Errorf("err = %v, want the open breaker, marked as an outage of the catalog", err)
	}
	if fake.callCount.Load() != callsBeforeOpenCall {
		t.Errorf("the open breaker still reached the catalog")
	}
}

func TestClient_CircuitBreaker_AnswersAreNotFailures(t *testing.T) {
	fake := &fakeCatalog{getGameFunc: func(context.Context, int32) (*pb.GetGameResponse, error) {
		return nil, status.Error(codes.NotFound, "no such game")
	}}
	client, _ := startFakeCatalog(t, fake, nil)

	for call := 0; call < 10; call++ {
		if exists, err := client.GameExists(context.Background(), 1); err != nil || exists {
			t.Fatalf("call %d: GameExists = (%v, %v), want (false, nil): a missing game must never open the breaker", call, exists, err)
		}
	}
}

func TestClient_CircuitBreaker_MistakesOfTheCallerAreNotFailuresOfTheCatalog(t *testing.T) {
	for _, code := range []codes.Code{codes.InvalidArgument, codes.PermissionDenied, codes.Canceled} {
		fake := &fakeCatalog{getGameFunc: func(context.Context, int32) (*pb.GetGameResponse, error) {
			return nil, status.Error(code, "no")
		}}
		client, _ := startFakeCatalog(t, fake, nil)

		for call := 0; call < 10; call++ {
			_, _ = client.GameExists(context.Background(), 1)
		}

		// an open breaker would stop the calls reaching the catalog after the third one
		if fake.callCount.Load() != 10 {
			t.Errorf("%v: the catalog received %d of 10 calls, want all (the breaker opened)", code, fake.callCount.Load())
		}
	}
}

func TestClient_CircuitBreaker_ClosesAgainWhenTheCatalogRecovers(t *testing.T) {
	var catalogIsDown atomic.Bool
	catalogIsDown.Store(true)
	fake := &fakeCatalog{getGameFunc: func(context.Context, int32) (*pb.GetGameResponse, error) {
		if catalogIsDown.Load() {
			return nil, status.Error(codes.Unavailable, "down")
		}
		return gameFound()
	}}
	client, logs := startFakeCatalog(t, fake, nil)
	for call := 0; call < 3; call++ {
		_, _ = client.GameExists(context.Background(), 1)
	}
	catalogIsDown.Store(false)

	time.Sleep(200 * time.Millisecond) // longer than OpenTimeout: the breaker lets a trial call through
	exists, err := client.GameExists(context.Background(), 1)

	if err != nil || !exists {
		t.Fatalf("GameExists = (%v, %v), want (true, nil) once the catalog is back", exists, err)
	}
	if !strings.Contains(logs.String(), `"to":"closed"`) {
		t.Errorf("logs = %s, want a record of the change back to the closed state", logs.String())
	}
}

func TestClient_CircuitBreaker_StateChangesAreLogged(t *testing.T) {
	fake := &fakeCatalog{getGameFunc: func(context.Context, int32) (*pb.GetGameResponse, error) {
		return nil, status.Error(codes.Unavailable, "down")
	}}
	client, logs := startFakeCatalog(t, fake, nil)
	for call := 0; call < 3; call++ {
		_, _ = client.GameExists(context.Background(), 1)
	}

	var entry map[string]any
	for _, line := range bytes.Split(logs.Bytes(), []byte("\n")) {
		var parsed map[string]any
		if json.Unmarshal(line, &parsed) == nil && parsed["msg"] == "circuit breaker state changed" {
			entry = parsed
		}
	}
	if entry == nil || entry["from"] != "closed" || entry["to"] != "open" || entry["name"] == nil {
		t.Errorf("log entry = %v, want name, from=closed and to=open", entry)
	}
}

func TestClient_NewWithTLS_DoesNotTalkPlaintext(t *testing.T) {
	fake := &fakeCatalog{getGameFunc: func(context.Context, int32) (*pb.GetGameResponse, error) { return gameFound() }}
	listener := bufconn.Listen(1 << 16)
	server := grpc.NewServer()
	pb.RegisterCatalogServiceServer(server, fake)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)

	client, err := New(Settings{Address: "passthrough:///bufnet", Timeout: 300 * time.Millisecond, UseTLS: true,
		Breaker: BreakerSettings{MinRequests: 3, FailureRatio: 0.5, Window: time.Minute, OpenTimeout: time.Second}},
		slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil)),
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer client.Close()

	if _, err := client.GameExists(context.Background(), 1); err == nil {
		t.Errorf("a TLS client reached a plaintext server, want a failed handshake")
	}
	if fake.callCount.Load() != 0 {
		t.Errorf("the plaintext server handled a call from a TLS client")
	}
}

// A service that rejects a call because it has too many in flight is busy for a moment: the
// call is repeated, and if it stays busy it counts as not available.
func TestClient_ABusyCatalogIsRetriedAndCountsAsUnavailable(t *testing.T) {
	fake := &fakeCatalog{getGameFunc: func(context.Context, int32) (*pb.GetGameResponse, error) {
		return nil, status.Error(codes.ResourceExhausted, "busy")
	}}
	client, _ := startFakeCatalog(t, fake, nil)

	_, err := client.GameExists(context.Background(), 1)

	if !errors.Is(err, domain.ErrGameCatalogUnavailable) {
		t.Errorf("err = %v, want it marked as an outage", err)
	}
	if calls := fake.callCount.Load(); calls != 3 {
		t.Errorf("%d calls, want 3 attempts", calls)
	}
}

// The breaker is for a service that cannot answer. One that sheds load is working, and shutting
// it out for the open timeout would turn a short peak into an outage.
func TestClient_CircuitBreaker_ABusyCatalogDoesNotOpenIt(t *testing.T) {
	fake := &fakeCatalog{getGameFunc: func(context.Context, int32) (*pb.GetGameResponse, error) {
		return nil, status.Error(codes.ResourceExhausted, "busy")
	}}
	client, _ := startFakeCatalog(t, fake, nil)

	for range 5 {
		_, err := client.GameExists(context.Background(), 1)
		if errors.Is(err, gobreaker.ErrOpenState) {
			t.Fatal("the breaker opened on a busy service")
		}
	}
}
