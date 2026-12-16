// Command gateway runs the public HTTP API of the application.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"google.golang.org/grpc"

	catalogpb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
	recommendpb "github.com/paciorek-lukasz/board-game-picker/proto/recommendgame"
	"github.com/paciorek-lukasz/board-game-picker/services/gateway/internal/config"
	"github.com/paciorek-lukasz/board-game-picker/services/gateway/internal/transport/httpapi"
	"github.com/paciorek-lukasz/board-game-picker/services/gateway/internal/upstream"
)

// Limits of the HTTP server: a client that sends or reads slowly must not hold a connection, and
// its memory, for as long as it likes.
const (
	readHeaderTimeout   = 5 * time.Second
	readTimeout         = 10 * time.Second
	writeTimeoutMargin  = 5 * time.Second // added to the request timeout, so that an answer is not cut off
	idleTimeout         = 60 * time.Second
	maxHeaderBytes      = 16 << 10
	gracefulStopTimeout = 10 * time.Second
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "gateway:", err)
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

	listener, err := net.Listen("tcp", settings.HTTPAddr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", settings.HTTPAddr, err)
	}

	catalogConnection, recommendGameConnection, err := connectToServices(settings, logger)
	if err != nil {
		return err
	}
	defer catalogConnection.Close()
	defer recommendGameConnection.Close()

	server := &http.Server{
		Handler: httpapi.NewHandler(httpapi.Options{
			Logger:         logger,
			MaxInFlight:    settings.MaxInFlight,
			RequestTimeout: settings.RequestTimeout,
			Catalog:        catalogpb.NewCatalogServiceClient(catalogConnection),
			RecommendGame:  recommendpb.NewRecommendGameServiceClient(recommendGameConnection),
		}),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      settings.RequestTimeout + writeTimeoutMargin,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve(listener) }()

	logger.Info("gateway started", "addr", listener.Addr().String(), "maxInFlight", settings.MaxInFlight,
		"catalog", settings.CatalogAddr, "recommendgame", settings.RecommendGameAddr)

	select {
	case err := <-serveErr:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
		logger.Info("shutting down")
	}

	shutdown(server, logger)

	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	return nil
}

// connectToServices prepares the connections to the services behind the gateway. They are made
// lazily, so the services do not have to be running yet.
func connectToServices(settings config.Config, logger *slog.Logger) (catalogConnection, recommendGameConnection *grpc.ClientConn, err error) {
	breaker := upstream.BreakerSettings{
		MinRequests:  settings.BreakerMinRequests,
		FailureRatio: settings.BreakerFailureRatio,
		Window:       settings.BreakerWindow,
		OpenTimeout:  settings.BreakerOpenTimeout,
	}
	catalogConnection, err = upstream.Dial("catalog", upstream.Settings{
		Address:     settings.CatalogAddr,
		CallTimeout: settings.CallTimeout,
		Breaker:     breaker,
		ReadMethods: upstream.ReadMethodsOf(catalogpb.CatalogService_ServiceDesc, "GetGames", "GetGame", "GetGameAttributes"),
	}, logger)
	if err != nil {
		return nil, nil, err
	}
	recommendGameConnection, err = upstream.Dial("recommendgame", upstream.Settings{
		Address:     settings.RecommendGameAddr,
		CallTimeout: settings.CallTimeout,
		Breaker:     breaker,
		ReadMethods: upstream.ReadMethodsOf(recommendpb.RecommendGameService_ServiceDesc,
			"GetRecommendation", "GetRandomGameForTonight", "GetBasedOnRatings", "GetSimilarGames"),
	}, logger)
	if err != nil {
		catalogConnection.Close()
		return nil, nil, err
	}
	return catalogConnection, recommendGameConnection, nil
}

// shutdown stops the server gracefully and falls back to a hard stop
// when requests in flight don't finish in time.
func shutdown(server *http.Server, logger *slog.Logger) {
	ctx, cancel := context.WithTimeout(context.Background(), gracefulStopTimeout)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		logger.Warn("graceful stop timed out, forcing stop", "error", err)
		_ = server.Close()
	}
}

func newLogger(level string) (*slog.Logger, error) {
	var logLevel slog.Level
	if err := logLevel.UnmarshalText([]byte(level)); err != nil {
		return nil, fmt.Errorf("invalid GATEWAY_LOG_LEVEL %q (use debug, info, warn or error): %w", level, err)
	}

	return slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: logLevel})), nil
}
