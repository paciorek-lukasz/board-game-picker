package usersclient

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	pb "github.com/paciorek-lukasz/board-game-picker/proto/users"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/domain"
)

// fakeUsersServer answers every call with failure (nil = success) and counts the calls. With
// failOnce only the first call fails.
type fakeUsersServer struct {
	pb.UnimplementedUsersServiceServer

	failure   error
	failOnce  bool
	callCount atomic.Int32
	lastGet   atomic.Pointer[pb.GetUserRequest] // abandoned calls may still be running
	delay     time.Duration                     // how long every answer takes
}

func (fake *fakeUsersServer) answer() error {
	callNumber := fake.callCount.Add(1)
	time.Sleep(fake.delay)
	if fake.failOnce && callNumber > 1 {
		return nil
	}
	return fake.failure
}

func (fake *fakeUsersServer) AddUser(_ context.Context, request *pb.AddUserRequest) (*pb.AddUserResponse, error) {
	if err := fake.answer(); err != nil {
		return nil, err
	}
	return &pb.AddUserResponse{User: &pb.User{Id: 5, Username: request.GetUsername(), DisplayName: request.GetDisplayName(), IsActive: true}}, nil
}

func (fake *fakeUsersServer) GetUser(_ context.Context, request *pb.GetUserRequest) (*pb.GetUserResponse, error) {
	fake.lastGet.Store(request)
	if err := fake.answer(); err != nil {
		return nil, err
	}
	return &pb.GetUserResponse{User: &pb.User{Id: 5, Username: "Anna", IsActive: true}}, nil
}

func startFakeUsers(t *testing.T, fake *fakeUsersServer) *Client {
	t.Helper()

	listener := bufconn.Listen(1 << 16)
	server := grpc.NewServer()
	pb.RegisterUsersServiceServer(server, fake)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)

	client, err := New(Settings{
		Address: "passthrough:///bufnet",
		Timeout: 500 * time.Millisecond,
		Breaker: BreakerSettings{MinRequests: 5, FailureRatio: 0.5, Window: time.Minute, OpenTimeout: time.Minute},
	}, slog.New(slog.NewTextHandler(io.Discard, nil)),
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func TestClient_ReturnsTheAccount(t *testing.T) {
	ctx := context.Background()
	fake := &fakeUsersServer{}
	client := startFakeUsers(t, fake)
	want := domain.Account{UserID: 5, Username: "Anna", IsActive: true}

	added, err := client.AddUser(ctx, "Anna", "Anna K")
	if err != nil || *added != want {
		t.Errorf("AddUser = (%+v, %v), want %+v", added, err, want)
	}
	byID, err := client.GetUser(ctx, 5)
	if err != nil || *byID != want || fake.lastGet.Load().GetId() != 5 {
		t.Errorf("GetUser = (%+v, %v) for %v", byID, err, fake.lastGet.Load())
	}
	byName, err := client.GetUserByUsername(ctx, "anna")
	if err != nil || *byName != want || fake.lastGet.Load().GetUsername() != "anna" {
		t.Errorf("GetUserByUsername = (%+v, %v) for %v", byName, err, fake.lastGet.Load())
	}
}

func TestClient_TellsTheAnswersOfUsersApart(t *testing.T) {
	ctx := context.Background()

	taken := startFakeUsers(t, &fakeUsersServer{failure: status.Error(codes.AlreadyExists, "taken")})
	if _, err := taken.AddUser(ctx, "anna", ""); !errors.Is(err, domain.ErrUsernameTaken) {
		t.Errorf("got %v, want ErrUsernameTaken", err)
	}

	missing := startFakeUsers(t, &fakeUsersServer{failure: status.Error(codes.NotFound, "no user")})
	if _, err := missing.GetUser(ctx, 5); !errors.Is(err, domain.ErrUserNotFound) {
		t.Errorf("got %v, want ErrUserNotFound", err)
	}

	refused := startFakeUsers(t, &fakeUsersServer{failure: status.Error(codes.InvalidArgument, "username must not contain whitespace")})
	var invalidInput *domain.InvalidInputError
	if _, err := refused.AddUser(ctx, "an na", ""); !errors.As(err, &invalidInput) || invalidInput.Message != "username must not contain whitespace" {
		t.Errorf("got %v, want InvalidInputError with the message of users", err)
	}
}

// A write is repeated only when it surely did not happen: users sheds load before doing
// anything, but an Unavailable answer can come after the user was stored (ADR 0003).
func TestClient_RepeatsAddUserOnlyWhenNothingWasStored(t *testing.T) {
	tests := map[string]struct {
		code      codes.Code
		wantCalls int32
	}{
		"too busy":    {codes.ResourceExhausted, 2},
		"unavailable": {codes.Unavailable, 1},
	}
	for name, testCase := range tests {
		t.Run(name, func(t *testing.T) {
			fake := &fakeUsersServer{failure: status.Error(testCase.code, "no"), failOnce: true}
			client := startFakeUsers(t, fake)

			_, err := client.AddUser(context.Background(), "anna", "")

			if calls := fake.callCount.Load(); calls != testCase.wantCalls {
				t.Errorf("%d calls, want %d", calls, testCase.wantCalls)
			}
			if wantError := testCase.wantCalls == 1; errors.Is(err, domain.ErrUsersUnavailable) != wantError {
				t.Errorf("err = %v", err)
			}
		})
	}
}

func TestClient_RepeatsAReadAfterATransientFailure(t *testing.T) {
	for _, code := range []codes.Code{codes.Unavailable, codes.ResourceExhausted} {
		fake := &fakeUsersServer{failure: status.Error(code, "no"), failOnce: true}
		client := startFakeUsers(t, fake)

		if _, err := client.GetUser(context.Background(), 5); err != nil || fake.callCount.Load() != 2 {
			t.Errorf("%v: err = %v after %d calls, want success on the second", code, err, fake.callCount.Load())
		}
	}
}

func TestClient_StopsAskingAUsersServiceThatKeepsFailing(t *testing.T) {
	fake := &fakeUsersServer{failure: status.Error(codes.Internal, "broken")}
	client := startFakeUsers(t, fake)

	for range 5 {
		_, _ = client.GetUser(context.Background(), 5)
	}
	_, err := client.GetUser(context.Background(), 5)

	if !errors.Is(err, domain.ErrUsersUnavailable) || fake.callCount.Load() != 5 {
		t.Errorf("err = %v after %d calls, want ErrUsersUnavailable without a sixth call", err, fake.callCount.Load())
	}
}

// A request that has already spent its time (waiting to hash a password) says nothing about the
// health of users, and must not open the breaker.
func TestClient_DoesNotBlameUsersWhenTheCallerRunsOutOfTime(t *testing.T) {
	fake := &fakeUsersServer{delay: 50 * time.Millisecond}
	client := startFakeUsers(t, fake)

	for range 8 {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
		_, err := client.GetUser(ctx, 5)
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, domain.ErrUsersUnavailable) {
			t.Fatalf("err = %v, want the deadline of the caller", err)
		}
	}

	if _, err := client.GetUser(context.Background(), 5); err != nil {
		t.Errorf("a call with enough time: %v", err)
	}
}
