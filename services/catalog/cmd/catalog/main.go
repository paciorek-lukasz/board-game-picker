// Command catalog runs the catalog gRPC service.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kelseyhightower/envconfig"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	pb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/games"
	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/transport/rpc"
)

const (
	dbPingTimeout       = 5 * time.Second
	gracefulStopTimeout = 10 * time.Second
)

// config is read from CATALOG_* environment variables.
type config struct {
	// Database: host, port, name and sslmode are plain settings (ConfigMap),
	// user and password are secrets (Kubernetes Secret).
	DBHost     string `envconfig:"DB_HOST" required:"true"`
	DBPort     string `envconfig:"DB_PORT" default:"5432"`
	DBName     string `envconfig:"DB_NAME" required:"true"`
	DBUser     string `envconfig:"DB_USER" required:"true"`
	DBPassword string `envconfig:"DB_PASSWORD" required:"true"`
	DBSSLMode  string `envconfig:"DB_SSLMODE" default:"disable"`

	// MaxInFlight is how many requests are served at the same time; further ones are rejected
	// at once. It bounds the memory the service needs under load.
	MaxInFlight int `envconfig:"MAX_IN_FLIGHT" default:"200"`

	GRPCAddr string `envconfig:"GRPC_ADDR" default:":50051"`
	// GRPCReflection exposes the full API description to anyone who can reach the
	// port (handy for grpcurl in development), so it is off unless asked for.
	GRPCReflection bool   `envconfig:"GRPC_REFLECTION" default:"false"`
	LogLevel       string `envconfig:"LOG_LEVEL" default:"info"` // debug, info, warn or error
}

// validate rejects values that would make the service misbehave silently.
func (c config) validate() error {
	if c.MaxInFlight < 1 {
		return fmt.Errorf("invalid CATALOG_MAX_IN_FLIGHT %d: must be at least 1", c.MaxInFlight)
	}
	return nil
}

// databaseURL builds the PostgreSQL connection URL. url.UserPassword takes
// care of escaping special characters in the user name and password.
func (c config) databaseURL() string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(c.DBUser, c.DBPassword),
		Host:     net.JoinHostPort(c.DBHost, c.DBPort),
		Path:     "/" + c.DBName,
		RawQuery: url.Values{"sslmode": {c.DBSSLMode}}.Encode(),
	}

	return u.String()
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "catalog:", err)
		os.Exit(1)
	}
}

func run() error {
	var cfg config
	if err := envconfig.Process("catalog", &cfg); err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if err := cfg.validate(); err != nil {
		return err
	}

	logger, err := newLogger(cfg.LogLevel)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.databaseURL())
	if err != nil {
		return fmt.Errorf("create database pool: %w", err)
	}
	defer pool.Close()

	pingCtx, cancel := context.WithTimeout(ctx, dbPingTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}

	lis, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", cfg.GRPCAddr, err)
	}

	srv := grpc.NewServer(grpc.ChainUnaryInterceptor(rpc.UnaryInterceptors(logger, cfg.MaxInFlight)...))

	pb.RegisterCatalogServiceServer(srv, rpc.NewGrpcServer(games.NewServiceWithPostgresDb(pool)))

	healthServer := health.NewServer()
	healthpb.RegisterHealthServer(srv, healthServer)
	healthServer.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)

	if cfg.GRPCReflection {
		reflection.Register(srv)
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(lis) }()

	logger.Info("catalog service started", "addr", lis.Addr().String(), "reflection", cfg.GRPCReflection)

	select {
	case err := <-serveErr:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
		logger.Info("shutting down")
	}

	healthServer.Shutdown() // report NOT_SERVING while in-flight calls finish
	shutdown(srv, logger)

	if err := <-serveErr; err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		return fmt.Errorf("serve: %w", err)
	}

	return nil
}

// shutdown stops the server gracefully and falls back to a hard stop
// when in-flight calls don't finish in time.
func shutdown(srv *grpc.Server, logger *slog.Logger) {
	done := make(chan struct{})
	go func() {
		srv.GracefulStop()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(gracefulStopTimeout):
		logger.Warn("graceful stop timed out, forcing stop")
		srv.Stop()
	}
}

func newLogger(level string) (*slog.Logger, error) {
	var l slog.Level
	if err := l.UnmarshalText([]byte(level)); err != nil {
		return nil, fmt.Errorf("invalid CATALOG_LOG_LEVEL %q (use debug, info, warn or error): %w", level, err)
	}

	return slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: l})), nil
}
