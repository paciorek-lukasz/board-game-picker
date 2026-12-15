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

	"github.com/paciorek-lukasz/board-game-picker/services/gateway/internal/config"
	"github.com/paciorek-lukasz/board-game-picker/services/gateway/internal/transport/httpapi"
)

// Limits of the HTTP server: a client that sends or reads slowly must not hold a connection, and
// its memory, for as long as it likes.
const (
	readHeaderTimeout   = 5 * time.Second
	readTimeout         = 10 * time.Second
	writeTimeout        = 15 * time.Second // longer than the 8 s a request may take (ADR 0004)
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

	server := &http.Server{
		Handler:           httpapi.NewHandler(httpapi.Options{Logger: logger, MaxInFlight: settings.MaxInFlight}),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve(listener) }()

	logger.Info("gateway started", "addr", listener.Addr().String(), "maxInFlight", settings.MaxInFlight)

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
