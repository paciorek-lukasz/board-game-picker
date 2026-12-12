// Command recommendgame runs the recommendgame gRPC service.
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

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	pb "github.com/paciorek-lukasz/board-game-picker/proto/recommendgame"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/catalogclient"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/config"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/resilience"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/service"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/transport/rpc"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/usersclient"
)

const gracefulStopTimeout = 10 * time.Second

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "recommendgame:", err)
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

	catalog, err := catalogclient.New(catalogclient.Settings{
		Address: settings.Catalog.Addr,
		Timeout: settings.Catalog.Timeout,
		UseTLS:  settings.Catalog.TLS,
		Breaker: breakerSettings(settings.Catalog),
	}, logger)
	if err != nil {
		return err
	}
	defer catalog.Close()

	users, err := usersclient.New(usersclient.Settings{
		Address: settings.Users.Addr,
		Timeout: settings.Users.Timeout,
		UseTLS:  settings.Users.TLS,
		Breaker: breakerSettings(settings.Users),
	}, logger)
	if err != nil {
		return err
	}
	defer users.Close()

	// the last thing that can fail before the server starts, so that no listener is left open
	listener, err := net.Listen("tcp", settings.GRPCAddr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", settings.GRPCAddr, err)
	}

	grpcServer := grpc.NewServer(grpc.ChainUnaryInterceptor(rpc.UnaryInterceptors(logger, settings.MaxInFlight)...))

	recommendService := service.New(users, catalog, settings.RequestTimeout,
		service.WithIndexTTL(settings.IndexTTL), service.WithMaxConcurrentRanking(settings.MaxConcurrentRanking))
	pb.RegisterRecommendGameServiceServer(grpcServer, rpc.NewGrpcServer(recommendService))

	healthServer := health.NewServer()
	healthpb.RegisterHealthServer(grpcServer, healthServer)
	healthServer.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)

	if settings.GRPCReflection {
		reflection.Register(grpcServer)
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- grpcServer.Serve(listener) }()

	logger.Info("recommendgame service started", "addr", listener.Addr().String(), "reflection", settings.GRPCReflection,
		"catalog", settings.Catalog.Addr, "catalogTLS", settings.Catalog.TLS,
		"users", settings.Users.Addr, "usersTLS", settings.Users.TLS)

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

func breakerSettings(dependency config.Dependency) resilience.BreakerSettings {
	return resilience.BreakerSettings{
		MinRequests:  dependency.BreakerMinRequests,
		FailureRatio: dependency.BreakerFailureRatio,
		Window:       dependency.BreakerWindow,
		OpenTimeout:  dependency.BreakerOpenTimeout,
	}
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
		return nil, fmt.Errorf("invalid RECOMMEND_LOG_LEVEL %q (use debug, info, warn or error): %w", level, err)
	}

	return slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: logLevel})), nil
}
