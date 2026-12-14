// Command auth runs the auth gRPC service; `auth seed` sets up the demo accounts and the
// first admin.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	pb "github.com/paciorek-lukasz/board-game-picker/proto/auth"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/config"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/limiter"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/password"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/repository/postgres"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/service"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/session"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/token"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/transport/rpc"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/usersclient"
)

const (
	dbPingTimeout       = 5 * time.Second
	gracefulStopTimeout = 10 * time.Second
	cleanupInterval     = time.Hour
)

func main() {
	command := run
	if len(os.Args) > 1 {
		command = func() error { return runSubcommand(os.Args[1], os.Args[2:]) }
	}
	if err := command(); err != nil {
		fmt.Fprintln(os.Stderr, "auth:", err)
		os.Exit(1)
	}
}

func run() error {
	settings, err := config.Load()
	if err != nil {
		return err
	}

	logger, err := newLogger(settings.LogLevel)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := connectToDatabase(ctx, settings.DatabaseURL())
	if err != nil {
		return err
	}
	defer pool.Close()

	privateKey, err := settings.PrivateKey()
	if err != nil {
		return err
	}

	users, err := newUsersClient(settings.UsersConnection, logger)
	if err != nil {
		return err
	}
	defer users.Close()

	authRepository := postgres.NewPostgresRepository(pool)
	authService, err := service.New(authRepository, users,
		password.NewHasher(limiter.New(settings.MaxConcurrentHashing)), token.NewIssuer(privateKey), time.Now, logger)
	if err != nil {
		return err
	}

	// the last thing that can fail before the server starts, so that no listener is left open
	listener, err := net.Listen("tcp", settings.GRPCAddr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", settings.GRPCAddr, err)
	}

	grpcServer := grpc.NewServer(grpc.ChainUnaryInterceptor(rpc.UnaryInterceptors(logger, settings.MaxInFlight)...))

	pb.RegisterAuthServiceServer(grpcServer, rpc.NewGrpcServer(authService))

	healthServer := health.NewServer()
	healthpb.RegisterHealthServer(grpcServer, healthServer)
	healthServer.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)

	if settings.GRPCReflection {
		reflection.Register(grpcServer)
	}

	cleanupTicker := time.NewTicker(cleanupInterval)
	defer cleanupTicker.Stop()
	go session.RunCleanup(ctx, authRepository, cleanupTicker.C, logger)

	serveErr := make(chan error, 1)
	go func() { serveErr <- grpcServer.Serve(listener) }()

	logger.Info("auth service started", "addr", listener.Addr().String(), "reflection", settings.GRPCReflection,
		"users", settings.UsersAddr, "usersTLS", settings.UsersTLS, "maxConcurrentHashing", settings.MaxConcurrentHashing)

	select {
	case err := <-serveErr:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
		logger.Info("shutting down")
	}

	healthServer.Shutdown() // report NOT_SERVING while in-flight calls finish
	shutdown(grpcServer, logger)

	if err := <-serveErr; err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		return fmt.Errorf("serve: %w", err)
	}

	return nil
}

func connectToDatabase(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("create database pool: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, dbPingTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

func newUsersClient(settings config.UsersConnection, logger *slog.Logger) (*usersclient.Client, error) {
	return usersclient.New(usersclient.Settings{
		Address: settings.UsersAddr,
		Timeout: settings.UsersTimeout,
		UseTLS:  settings.UsersTLS,
		Breaker: usersclient.BreakerSettings{
			MinRequests:  settings.UsersBreakerMinRequests,
			FailureRatio: settings.UsersBreakerFailureRatio,
			Window:       settings.UsersBreakerWindow,
			OpenTimeout:  settings.UsersBreakerOpenTimeout,
		},
	}, logger)
}

// shutdown stops the server gracefully and falls back to a hard stop
// when in-flight calls don't finish in time.
func shutdown(grpcServer *grpc.Server, logger *slog.Logger) {
	done := make(chan struct{})
	go func() {
		grpcServer.GracefulStop()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(gracefulStopTimeout):
		logger.Warn("graceful stop timed out, forcing stop")
		grpcServer.Stop()
	}
}

func newLogger(level string) (*slog.Logger, error) {
	var logLevel slog.Level
	if err := logLevel.UnmarshalText([]byte(level)); err != nil {
		return nil, fmt.Errorf("invalid AUTH_LOG_LEVEL %q (use debug, info, warn or error): %w", level, err)
	}

	return slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: logLevel})), nil
}
