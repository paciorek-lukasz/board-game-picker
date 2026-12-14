// Command users runs the users gRPC service.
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

	pb "github.com/paciorek-lukasz/board-game-picker/proto/users"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/catalogclient"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/config"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/repository/postgres"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/service"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/transport/rpc"
)

const (
	dbPingTimeout       = 5 * time.Second
	gracefulStopTimeout = 10 * time.Second
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "users:", err)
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

	pool, err := pgxpool.New(ctx, settings.DatabaseURL())
	if err != nil {
		return fmt.Errorf("create database pool: %w", err)
	}
	defer pool.Close()

	pingCtx, cancel := context.WithTimeout(ctx, dbPingTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}

	catalog, err := catalogclient.New(catalogclient.Settings{
		Address: settings.CatalogAddr,
		Timeout: settings.CatalogTimeout,
		UseTLS:  settings.CatalogTLS,
		Breaker: catalogclient.BreakerSettings{
			MinRequests:  settings.CatalogBreakerMinRequests,
			FailureRatio: settings.CatalogBreakerFailureRatio,
			Window:       settings.CatalogBreakerWindow,
			OpenTimeout:  settings.CatalogBreakerOpenTimeout,
		},
	}, logger)
	if err != nil {
		return err
	}
	defer catalog.Close()

	// the last thing that can fail before the server starts, so that no listener is left open
	listener, err := net.Listen("tcp", settings.GRPCAddr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", settings.GRPCAddr, err)
	}

	grpcServer := grpc.NewServer(grpc.ChainUnaryInterceptor(rpc.UnaryInterceptors(logger, settings.MaxInFlight)...))

	usersService := service.New(postgres.NewPostgresRepository(pool), catalog)
	pb.RegisterUsersServiceServer(grpcServer, rpc.NewGrpcServer(usersService))

	healthServer := health.NewServer()
	healthpb.RegisterHealthServer(grpcServer, healthServer)
	healthServer.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)

	if settings.GRPCReflection {
		reflection.Register(grpcServer)
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- grpcServer.Serve(listener) }()

	logger.Info("users service started", "addr", listener.Addr().String(), "reflection", settings.GRPCReflection,
		"catalog", settings.CatalogAddr, "catalogTLS", settings.CatalogTLS)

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
		return nil, fmt.Errorf("invalid USERS_LOG_LEVEL %q (use debug, info, warn or error): %w", level, err)
	}

	return slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: logLevel})), nil
}
