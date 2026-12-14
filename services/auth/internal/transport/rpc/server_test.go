package rpc

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/paciorek-lukasz/board-game-picker/proto/auth"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/domain"
)

var accessExpiry = time.Date(2026, 12, 1, 12, 15, 0, 0, time.FixedZone("CET", 3600))

// fakeAuthService records the arguments of the last call; with failure set every call fails.
type fakeAuthService struct {
	failure     error
	received    []any
	hasDeadline bool
}

func (fake *fakeAuthService) record(ctx context.Context, arguments ...any) error {
	_, fake.hasDeadline = ctx.Deadline()
	fake.received = arguments
	return fake.failure
}

func exampleTokens() domain.Tokens {
	return domain.Tokens{AccessToken: "access", AccessTokenExpiresAt: accessExpiry, RefreshToken: "refresh"}
}

func (fake *fakeAuthService) Register(ctx context.Context, username, password, displayName string) (*domain.SignedIn, error) {
	if err := fake.record(ctx, username, password, displayName); err != nil {
		return nil, err
	}
	return &domain.SignedIn{UserID: 7, Tokens: exampleTokens()}, nil
}

func (fake *fakeAuthService) Login(ctx context.Context, username, password string) (*domain.SignedIn, error) {
	if err := fake.record(ctx, username, password); err != nil {
		return nil, err
	}
	return &domain.SignedIn{UserID: 7, Tokens: exampleTokens()}, nil
}

func (fake *fakeAuthService) Refresh(ctx context.Context, refreshToken string) (*domain.Tokens, error) {
	if err := fake.record(ctx, refreshToken); err != nil {
		return nil, err
	}
	tokens := exampleTokens()
	return &tokens, nil
}

func (fake *fakeAuthService) Logout(ctx context.Context, refreshToken string) error {
	return fake.record(ctx, refreshToken)
}

func (fake *fakeAuthService) SetRole(ctx context.Context, userID int64, role domain.Role) error {
	return fake.record(ctx, userID, role)
}

func wantReceived(t *testing.T, fake *fakeAuthService, want ...any) {
	t.Helper()
	if len(fake.received) != len(want) {
		t.Fatalf("service received %v, want %v", fake.received, want)
	}
	for position := range want {
		if fake.received[position] != want[position] {
			t.Errorf("argument %d = %v, want %v", position, fake.received[position], want[position])
		}
	}
	if !fake.hasDeadline {
		t.Error("the call has no timeout")
	}
}

func wantTokens(t *testing.T, got *pb.TokenPair) {
	t.Helper()
	// ISO 8601 in UTC
	if got.GetAccessToken() != "access" || got.GetRefreshToken() != "refresh" || got.GetAccessTokenExpiresAt() != "2026-12-01T11:15:00Z" {
		t.Errorf("tokens = %v", got)
	}
}

func TestGrpcServer_PassesEveryCallToTheService(t *testing.T) {
	ctx := context.Background()
	fake := &fakeAuthService{}
	server := NewGrpcServer(fake)

	registered, err := server.Register(ctx, &pb.RegisterRequest{Username: "anna", Password: "long enough", DisplayName: "Anna"})
	if err != nil || registered.GetUserId() != 7 {
		t.Fatalf("Register = (%v, %v)", registered, err)
	}
	wantReceived(t, fake, "anna", "long enough", "Anna")
	wantTokens(t, registered.GetTokens())

	signedIn, err := server.Login(ctx, &pb.LoginRequest{Username: "anna", Password: "long enough"})
	if err != nil || signedIn.GetUserId() != 7 {
		t.Fatalf("Login = (%v, %v)", signedIn, err)
	}
	wantReceived(t, fake, "anna", "long enough")
	wantTokens(t, signedIn.GetTokens())

	refreshed, err := server.Refresh(ctx, &pb.RefreshRequest{RefreshToken: "old"})
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	wantReceived(t, fake, "old")
	wantTokens(t, refreshed.GetTokens())

	if _, err := server.Logout(ctx, &pb.LogoutRequest{RefreshToken: "old"}); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	wantReceived(t, fake, "old")

	for protoRole, domainRole := range map[pb.Role]domain.Role{pb.Role_ROLE_USER: domain.RoleUser, pb.Role_ROLE_ADMIN: domain.RoleAdmin} {
		if _, err := server.SetRole(ctx, &pb.SetRoleRequest{UserId: 7, Role: protoRole}); err != nil {
			t.Fatalf("SetRole: %v", err)
		}
		wantReceived(t, fake, int64(7), domainRole)
	}
}

func TestGrpcServer_RefusesAMissingOrUnknownRole(t *testing.T) {
	for _, role := range []pb.Role{pb.Role_ROLE_UNSPECIFIED, pb.Role(99)} {
		fake := &fakeAuthService{}
		_, err := NewGrpcServer(fake).SetRole(context.Background(), &pb.SetRoleRequest{UserId: 7, Role: role})

		if status.Code(err) != codes.InvalidArgument || fake.received != nil {
			t.Errorf("role %v: err = %v, service called with %v", role, err, fake.received)
		}
	}
}

func TestGrpcServer_PassesOnTheStatusOfTheService(t *testing.T) {
	ctx := context.Background()
	server := NewGrpcServer(&fakeAuthService{failure: status.Error(codes.Unauthenticated, "wrong")})

	_, registerError := server.Register(ctx, &pb.RegisterRequest{})
	_, loginError := server.Login(ctx, &pb.LoginRequest{})
	_, refreshError := server.Refresh(ctx, &pb.RefreshRequest{})
	_, logoutError := server.Logout(ctx, &pb.LogoutRequest{})
	_, setRoleError := server.SetRole(ctx, &pb.SetRoleRequest{UserId: 7, Role: pb.Role_ROLE_USER})

	for name, err := range map[string]error{"Register": registerError, "Login": loginError, "Refresh": refreshError, "Logout": logoutError, "SetRole": setRoleError} {
		if status.Code(err) != codes.Unauthenticated {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestLogging_DoesNotWritePasswordsOrTokens(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	server := NewGrpcServer(&fakeAuthService{})

	_, err := LoggingInterceptor(logger)(context.Background(),
		&pb.LoginRequest{Username: "anna", Password: "secret-password"},
		&grpc.UnaryServerInfo{FullMethod: "/auth.AuthService/Login"},
		func(ctx context.Context, request any) (any, error) {
			return server.Login(ctx, request.(*pb.LoginRequest))
		})

	if err != nil || logs.Len() == 0 {
		t.Fatalf("err = %v, logs = %q", err, logs.String())
	}
	for _, secret := range []string{"secret-password", "access", "refresh"} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("the log contains %q: %s", secret, logs.String())
		}
	}
}
