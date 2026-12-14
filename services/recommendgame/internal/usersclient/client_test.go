package usersclient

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

	pb "github.com/paciorek-lukasz/board-game-picker/proto/users"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/resilience"
)

// fakeUsers is an in-memory users server: every GetShelf call is counted, remembered and
// answered by getShelfFunc.
type fakeUsers struct {
	pb.UnimplementedUsersServiceServer

	getShelfFunc func(ctx context.Context, callNumber int32, request *pb.GetShelfRequest) (*pb.GetShelfResponse, error)
	callCount    atomic.Int32

	mutex    sync.Mutex
	requests []*pb.GetShelfRequest
}

func (fake *fakeUsers) GetShelf(ctx context.Context, request *pb.GetShelfRequest) (*pb.GetShelfResponse, error) {
	fake.mutex.Lock()
	fake.requests = append(fake.requests, request)
	fake.mutex.Unlock()

	return fake.getShelfFunc(ctx, fake.callCount.Add(1), request)
}

func (fake *fakeUsers) receivedRequests() []*pb.GetShelfRequest {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	return append([]*pb.GetShelfRequest(nil), fake.requests...)
}

// shelfOf serves a shelf of the given number of owned games (ids 1..total) page by page.
func shelfOf(total int) func(context.Context, int32, *pb.GetShelfRequest) (*pb.GetShelfResponse, error) {
	return func(_ context.Context, _ int32, request *pb.GetShelfRequest) (*pb.GetShelfResponse, error) {
		var items []*pb.ShelfItem
		for position := int(request.GetOffset()); position < total && len(items) < int(request.GetLimit()); position++ {
			items = append(items, &pb.ShelfItem{GameId: int64(position + 1), Section: pb.ShelfSection_SHELF_SECTION_OWNED})
		}
		return &pb.GetShelfResponse{Items: items, Total: int64(total)}, nil
	}
}

func startFakeUsers(t *testing.T, fake *fakeUsers, adjustSettings func(*Settings)) *Client {
	t.Helper()

	listener := bufconn.Listen(1 << 16)
	server := grpc.NewServer()
	pb.RegisterUsersServiceServer(server, fake)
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

func TestClient_GetShelf_AsksForTheUserAndTheSection(t *testing.T) {
	tests := []struct {
		section     domain.ShelfSection
		wantSection pb.ShelfSection
	}{
		{domain.ShelfSectionAll, pb.ShelfSection_SHELF_SECTION_UNSPECIFIED},
		{domain.ShelfSectionOwned, pb.ShelfSection_SHELF_SECTION_OWNED},
		{domain.ShelfSectionWishlist, pb.ShelfSection_SHELF_SECTION_WISHLIST},
	}

	for _, tt := range tests {
		t.Run(string(tt.section)+" section", func(t *testing.T) {
			fake := &fakeUsers{getShelfFunc: shelfOf(1)}
			client := startFakeUsers(t, fake, nil)

			if _, err := client.GetShelf(context.Background(), 42, tt.section); err != nil {
				t.Fatalf("GetShelf: %v", err)
			}

			requests := fake.receivedRequests()
			if len(requests) != 1 || requests[0].GetId() != 42 || requests[0].GetSection() != tt.wantSection ||
				requests[0].GetLimit() != pageSize {
				t.Errorf("users received %v, want one request for user 42, section %v, limit %d", requests, tt.wantSection, pageSize)
			}
		})
	}
}

func TestClient_GetShelf_MapsTheItems(t *testing.T) {
	fake := &fakeUsers{getShelfFunc: func(context.Context, int32, *pb.GetShelfRequest) (*pb.GetShelfResponse, error) {
		return &pb.GetShelfResponse{Total: 3, Items: []*pb.ShelfItem{
			{GameId: 5, Section: pb.ShelfSection_SHELF_SECTION_OWNED, Rating: ptr(int32(9)), Notes: ptr("fun")},
			{GameId: 6, Section: pb.ShelfSection_SHELF_SECTION_WISHLIST},
			{GameId: 7, Section: pb.ShelfSection_SHELF_SECTION_OWNED},
		}}, nil
	}}
	client := startFakeUsers(t, fake, nil)

	got, err := client.GetShelf(context.Background(), 1, domain.ShelfSectionAll)

	want := []domain.ShelfItem{
		{GameID: 5, Section: domain.ShelfSectionOwned, Rating: 9},
		{GameID: 6, Section: domain.ShelfSectionWishlist},
		{GameID: 7, Section: domain.ShelfSectionOwned},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("GetShelf = (%+v, %v), want (%+v, nil)", got, err, want)
	}
}

func TestClient_GetShelf_ReadsEveryPage(t *testing.T) {
	fake := &fakeUsers{getShelfFunc: shelfOf(1200)}
	client := startFakeUsers(t, fake, nil)

	got, err := client.GetShelf(context.Background(), 1, domain.ShelfSectionOwned)

	if err != nil || len(got) != 1200 {
		t.Fatalf("GetShelf = (%d items, %v), want all 1200 items", len(got), err)
	}
	for position, item := range got {
		if item.GameID != int64(position+1) {
			t.Fatalf("item %d has game id %d, want %d (order and completeness)", position, item.GameID, position+1)
		}
	}

	var offsets []int32
	for _, request := range fake.receivedRequests() {
		offsets = append(offsets, request.GetOffset())
	}
	if !reflect.DeepEqual(offsets, []int32{0, 500, 1000}) {
		t.Errorf("offsets asked for = %v, want [0 500 1000]", offsets)
	}
}

func TestClient_GetShelf_EmptyShelfIsNotAnError(t *testing.T) {
	fake := &fakeUsers{getShelfFunc: shelfOf(0)}
	client := startFakeUsers(t, fake, nil)

	got, err := client.GetShelf(context.Background(), 1, domain.ShelfSectionAll)

	if err != nil || len(got) != 0 {
		t.Errorf("GetShelf = (%v, %v), want an empty shelf and no error", got, err)
	}
	if fake.callCount.Load() != 1 {
		t.Errorf("users received %d calls, want 1", fake.callCount.Load())
	}
}

func TestClient_GetShelf_StopsWhenAPageComesBackEmptyBeforeTheTotal(t *testing.T) {
	// the shelf shrank between two pages: the total still says 1000 but there is nothing more
	fake := &fakeUsers{getShelfFunc: func(_ context.Context, _ int32, request *pb.GetShelfRequest) (*pb.GetShelfResponse, error) {
		if request.GetOffset() == 0 {
			firstPage, _ := shelfOf(500)(context.Background(), 0, request)
			firstPage.Total = 1000
			return firstPage, nil
		}
		return &pb.GetShelfResponse{Total: 1000}, nil
	}}
	client := startFakeUsers(t, fake, nil)

	got, err := client.GetShelf(context.Background(), 1, domain.ShelfSectionAll)

	if err != nil || len(got) != 500 {
		t.Errorf("GetShelf = (%d items, %v), want the 500 items that exist and no error", len(got), err)
	}
	if fake.callCount.Load() != 2 {
		t.Errorf("users received %d calls, want 2 (no endless loop)", fake.callCount.Load())
	}
}

func TestClient_GetShelf_UnknownUser(t *testing.T) {
	fake := &fakeUsers{getShelfFunc: func(context.Context, int32, *pb.GetShelfRequest) (*pb.GetShelfResponse, error) {
		return nil, status.Error(codes.NotFound, "user not found")
	}}
	client := startFakeUsers(t, fake, nil)

	_, err := client.GetShelf(context.Background(), 99, domain.ShelfSectionAll)

	if !errors.Is(err, domain.ErrUserNotFound) || errors.Is(err, domain.ErrUsersUnavailable) {
		t.Errorf("err = %v, want ErrUserNotFound (an answer, not an outage)", err)
	}
	if fake.callCount.Load() != 1 {
		t.Errorf("users received %d calls, want 1 (answers must not be retried)", fake.callCount.Load())
	}
}

func TestClient_GetShelf_RetriesATransientFailure(t *testing.T) {
	fake := &fakeUsers{getShelfFunc: func(ctx context.Context, callNumber int32, request *pb.GetShelfRequest) (*pb.GetShelfResponse, error) {
		if callNumber == 1 {
			return nil, status.Error(codes.Unavailable, "restarting")
		}
		return shelfOf(2)(ctx, callNumber, request)
	}}
	client := startFakeUsers(t, fake, nil)

	got, err := client.GetShelf(context.Background(), 1, domain.ShelfSectionAll)

	if err != nil || len(got) != 2 {
		t.Errorf("GetShelf = (%v, %v), want two items after the retry", got, err)
	}
	if fake.callCount.Load() != 2 {
		t.Errorf("users received %d calls, want 2", fake.callCount.Load())
	}
}

func TestClient_GetShelf_GivesUpAfterThreeAttempts(t *testing.T) {
	fake := &fakeUsers{getShelfFunc: func(context.Context, int32, *pb.GetShelfRequest) (*pb.GetShelfResponse, error) {
		return nil, status.Error(codes.Unavailable, "down")
	}}
	client := startFakeUsers(t, fake, nil)

	_, err := client.GetShelf(context.Background(), 1, domain.ShelfSectionAll)

	if !errors.Is(err, domain.ErrUsersUnavailable) {
		t.Errorf("err = %v, want it marked as an outage of the users service", err)
	}
	if fake.callCount.Load() != 3 {
		t.Errorf("users received %d calls, want 3 attempts", fake.callCount.Load())
	}
}

func TestClient_GetShelf_DoesNotRetryOtherFailures(t *testing.T) {
	for _, code := range []codes.Code{codes.InvalidArgument, codes.Internal, codes.PermissionDenied} {
		fake := &fakeUsers{getShelfFunc: func(context.Context, int32, *pb.GetShelfRequest) (*pb.GetShelfResponse, error) {
			return nil, status.Error(code, "no")
		}}
		client := startFakeUsers(t, fake, nil)

		_, err := client.GetShelf(context.Background(), 1, domain.ShelfSectionAll)

		if err == nil || fake.callCount.Load() != 1 {
			t.Errorf("%v: err = %v, calls = %d, want an error after exactly one call", code, err, fake.callCount.Load())
		}
		if errors.Is(err, domain.ErrUsersUnavailable) || errors.Is(err, domain.ErrUserNotFound) {
			t.Errorf("%v: the error is marked as an outage or a missing user, want it left unmarked", code)
		}
		if status.Code(err) != code {
			t.Errorf("%v: the status code of the answer got lost: %v", code, err)
		}
	}
}

func TestClient_GetShelf_StopsWaitingAfterTheTimeout(t *testing.T) {
	fake := &fakeUsers{getShelfFunc: func(ctx context.Context, _ int32, _ *pb.GetShelfRequest) (*pb.GetShelfResponse, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	client := startFakeUsers(t, fake, func(settings *Settings) { settings.Timeout = 100 * time.Millisecond })

	started := time.Now()
	_, err := client.GetShelf(context.Background(), 1, domain.ShelfSectionAll)

	if !errors.Is(err, domain.ErrUsersUnavailable) {
		t.Errorf("err = %v, want it marked as an outage of the users service", err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Errorf("the call took %v, want it to end around the 100ms timeout", elapsed)
	}
}

func TestClient_CircuitBreaker_OpensAfterRepeatedFailuresAndFailsFast(t *testing.T) {
	fake := &fakeUsers{getShelfFunc: func(context.Context, int32, *pb.GetShelfRequest) (*pb.GetShelfResponse, error) {
		return nil, status.Error(codes.Unavailable, "down")
	}}
	client := startFakeUsers(t, fake, nil)

	for range 3 { // MinRequests = 3 failed calls trip the breaker
		_, _ = client.GetShelf(context.Background(), 1, domain.ShelfSectionAll)
	}
	callsBeforeOpenCall := fake.callCount.Load()
	_, err := client.GetShelf(context.Background(), 1, domain.ShelfSectionAll)

	if !errors.Is(err, gobreaker.ErrOpenState) || !errors.Is(err, domain.ErrUsersUnavailable) {
		t.Errorf("err = %v, want the open breaker, marked as an outage of the users service", err)
	}
	if fake.callCount.Load() != callsBeforeOpenCall {
		t.Errorf("the open breaker still reached the users service")
	}
}

func TestClient_CircuitBreaker_AMissingUserIsNotAFailure(t *testing.T) {
	fake := &fakeUsers{getShelfFunc: func(context.Context, int32, *pb.GetShelfRequest) (*pb.GetShelfResponse, error) {
		return nil, status.Error(codes.NotFound, "user not found")
	}}
	client := startFakeUsers(t, fake, nil)

	for range 10 {
		_, _ = client.GetShelf(context.Background(), 1, domain.ShelfSectionAll)
	}

	if fake.callCount.Load() != 10 {
		t.Errorf("users received %d of 10 calls, want all (the breaker opened on answers)", fake.callCount.Load())
	}
}

func TestClient_NewWithTLS_DoesNotTalkPlaintext(t *testing.T) {
	fake := &fakeUsers{getShelfFunc: shelfOf(1)}
	listener := bufconn.Listen(1 << 16)
	server := grpc.NewServer()
	pb.RegisterUsersServiceServer(server, fake)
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

	if _, err := client.GetShelf(context.Background(), 1, domain.ShelfSectionAll); err == nil {
		t.Errorf("a TLS client reached a plaintext server, want a failed handshake")
	}
	if fake.callCount.Load() != 0 {
		t.Errorf("the plaintext server handled a call from a TLS client")
	}
}

func ptr[T any](value T) *T { return &value }

// A service that rejects a call because it has too many in flight is busy for a moment: the
// call is repeated, and if it stays busy it counts as not available.
func TestClient_ABusyUsersIsRetriedAndCountsAsUnavailable(t *testing.T) {
	fake := &fakeUsers{getShelfFunc: func(context.Context, int32, *pb.GetShelfRequest) (*pb.GetShelfResponse, error) {
		return nil, status.Error(codes.ResourceExhausted, "busy")
	}}
	client := startFakeUsers(t, fake, nil)

	_, err := client.GetShelf(context.Background(), 1, domain.ShelfSectionAll)

	if !errors.Is(err, domain.ErrUsersUnavailable) {
		t.Errorf("err = %v, want it marked as an outage", err)
	}
	if calls := len(fake.receivedRequests()); calls != 3 {
		t.Errorf("%d calls, want 3 attempts", calls)
	}
}

// The breaker is for a service that cannot answer. One that sheds load is working, and shutting
// it out for the open timeout would turn a short peak into an outage.
func TestClient_CircuitBreaker_ABusyUsersDoesNotOpenIt(t *testing.T) {
	fake := &fakeUsers{getShelfFunc: func(context.Context, int32, *pb.GetShelfRequest) (*pb.GetShelfResponse, error) {
		return nil, status.Error(codes.ResourceExhausted, "busy")
	}}
	client := startFakeUsers(t, fake, nil)

	for range 5 {
		_, err := client.GetShelf(context.Background(), 1, domain.ShelfSectionAll)
		if errors.Is(err, gobreaker.ErrOpenState) {
			t.Fatal("the breaker opened on a busy service")
		}
	}
}
