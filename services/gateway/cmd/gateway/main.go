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

	authpb "github.com/paciorek-lukasz/board-game-picker/proto/auth"
	catalogpb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
	recommendpb "github.com/paciorek-lukasz/board-game-picker/proto/recommendgame"
	userspb "github.com/paciorek-lukasz/board-game-picker/proto/users"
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

	accessTokenPublicKey, err := settings.PublicKey()
	if err != nil {
		return err
	}

	connections, err := connectToServices(settings, logger)
	if err != nil {
		return err
	}
	defer connections.close()

	server := &http.Server{
		Handler: httpapi.NewHandler(httpapi.Options{
			Logger:         logger,
			MaxInFlight:    settings.MaxInFlight,
			RequestTimeout: settings.RequestTimeout,
			SecureCookie:   settings.CookieSecure,
			TrustedProxies: settings.TrustedProxyNetworks(),
			RateLimits: httpapi.RateLimits{
				LoginPerMinutePerIP:         settings.LoginRatePerMinute,
				RequestsPerMinutePerIP:      settings.RequestRatePerMinute,
				RequestsPerMinutePerAccount: settings.AccountRatePerMinute,
				MaxTrackedKeys:              settings.RateLimitMaxKeys,
			},

			AccessTokenPublicKey: accessTokenPublicKey,
			Auth:                 authpb.NewAuthServiceClient(connections.auth),
			Users:                userspb.NewUsersServiceClient(connections.users),
			Catalog:              catalogpb.NewCatalogServiceClient(connections.catalog),
			RecommendGame:        recommendpb.NewRecommendGameServiceClient(connections.recommendGame),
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
		"auth", settings.AuthAddr, "catalog", settings.CatalogAddr, "recommendgame", settings.RecommendGameAddr, "users", settings.UsersAddr,
		"secureCookie", settings.CookieSecure,
		"trustedProxies", len(settings.TrustedProxies))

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

// serviceConnections are the connections to the services behind the gateway.
type serviceConnections struct {
	auth          *grpc.ClientConn
	catalog       *grpc.ClientConn
	recommendGame *grpc.ClientConn
	users         *grpc.ClientConn
}

func (connections serviceConnections) close() {
	connections.auth.Close()
	connections.catalog.Close()
	connections.recommendGame.Close()
	connections.users.Close()
}

// connectToServices prepares the connections to the services behind the gateway. They are made
// lazily, so the services do not have to be running yet. Only reads are repeated: auth has none.
func connectToServices(settings config.Config, logger *slog.Logger) (serviceConnections, error) {
	dial := func(name, address string, readMethods []string) (*grpc.ClientConn, error) {
		return upstream.Dial(name, upstream.Settings{
			Address:     address,
			CallTimeout: settings.CallTimeout,
			ReadMethods: readMethods,
			Breaker: upstream.BreakerSettings{
				MinRequests:  settings.BreakerMinRequests,
				FailureRatio: settings.BreakerFailureRatio,
				Window:       settings.BreakerWindow,
				OpenTimeout:  settings.BreakerOpenTimeout,
			},
		}, logger)
	}

	var connections serviceConnections
	var err error
	if connections.auth, err = dial("auth", settings.AuthAddr, nil); err != nil {
		return serviceConnections{}, err
	}
	if connections.catalog, err = dial("catalog", settings.CatalogAddr,
		upstream.ReadMethodsOf(catalogpb.CatalogService_ServiceDesc, "GetGames", "GetGame", "GetGameAttributes")); err != nil {
		connections.auth.Close()
		return serviceConnections{}, err
	}
	if connections.recommendGame, err = dial("recommendgame", settings.RecommendGameAddr,
		upstream.ReadMethodsOf(recommendpb.RecommendGameService_ServiceDesc,
			"GetRecommendation", "GetRandomGameForTonight", "GetBasedOnRatings", "GetSimilarGames")); err != nil {
		connections.auth.Close()
		connections.catalog.Close()
		return serviceConnections{}, err
	}
	if connections.users, err = dial("users", settings.UsersAddr,
		upstream.ReadMethodsOf(userspb.UsersService_ServiceDesc, "GetUsers", "GetUser", "GetShelf")); err != nil {
		connections.close()
		return serviceConnections{}, err
	}
	return connections, nil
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
