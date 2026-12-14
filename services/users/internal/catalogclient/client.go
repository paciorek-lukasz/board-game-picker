// Package catalogclient talks to the catalog service. It answers one question for the users
// service: does a game exist? Calls have a timeout, a transient failure is retried, and a
// circuit breaker stops calls to a catalog that keeps failing, so that the users service does
// not wait on a dead dependency.
package catalogclient

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/sony/gobreaker/v2"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	pb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
)

// retryServiceConfig makes gRPC retry GetGame (a read, so it is safe to repeat) up to 3 times
// when the catalog is Unavailable
// or too busy to take the call (ResourceExhausted). Waits grow from 50 ms to 200 ms, each randomised (jitter) by
// gRPC so that many instances do not retry at the same moment. The whole call still has to fit
// in Settings.Timeout. Answers such as NotFound, and DeadlineExceeded, are never retried.
const retryServiceConfig = `{
  "methodConfig": [{
    "name": [{"service": "catalog.CatalogService", "method": "GetGame"}],
    "retryPolicy": {
      "maxAttempts": 3,
      "initialBackoff": "0.05s",
      "maxBackoff": "0.2s",
      "backoffMultiplier": 2,
      "retryableStatusCodes": ["UNAVAILABLE", "RESOURCE_EXHAUSTED"]
    }
  }]
}`

// Settings configure the connection to the catalog.
type Settings struct {
	Address string        // host:port of the catalog gRPC server
	Timeout time.Duration // limit of one GameExists call, retries included
	UseTLS  bool          // TLS with the system root certificates; plaintext otherwise
	Breaker BreakerSettings
}

// BreakerSettings configure the circuit breaker.
type BreakerSettings struct {
	MinRequests  uint32        // the breaker never opens on fewer calls than this in the window
	FailureRatio float64       // opens when failed/all calls in the window reaches it (0-1)
	Window       time.Duration // while closed, the counters are cleared this often
	OpenTimeout  time.Duration // how long the breaker stays open before it lets a trial call through
}

type Client struct {
	connection *grpc.ClientConn
	catalog    pb.CatalogServiceClient
	breaker    *gobreaker.CircuitBreaker[bool]
	timeout    time.Duration
}

// New prepares the client. The connection is established lazily, so the catalog does not have
// to be running yet. extraDialOptions come last and can override the defaults (used by tests).
func New(settings Settings, logger *slog.Logger, extraDialOptions ...grpc.DialOption) (*Client, error) {
	transportCredentials := credentials.TransportCredentials(insecure.NewCredentials())
	if settings.UseTLS {
		transportCredentials = credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12})
	}

	dialOptions := append([]grpc.DialOption{
		grpc.WithTransportCredentials(transportCredentials),
		grpc.WithDefaultServiceConfig(retryServiceConfig),
	}, extraDialOptions...)

	connection, err := grpc.NewClient(settings.Address, dialOptions...)
	if err != nil {
		return nil, fmt.Errorf("create catalog client for %s: %w", settings.Address, err)
	}

	return &Client{
		connection: connection,
		catalog:    pb.NewCatalogServiceClient(connection),
		breaker:    newCircuitBreaker(settings.Breaker, logger),
		timeout:    settings.Timeout,
	}, nil
}

func (client *Client) Close() error { return client.connection.Close() }

// GameExists asks the catalog whether the game exists. A missing game is a normal answer
// (false, nil). An error means that the answer is unknown. When the catalog is down, timed out
// or the circuit breaker is open, the error wraps domain.ErrGameCatalogUnavailable; any other
// error is an answer the catalog gave that this client cannot use (for example a rejected call).
func (client *Client) GameExists(ctx context.Context, gameID int64) (bool, error) {
	gameExists, err := client.breaker.Execute(func() (bool, error) {
		callCtx, cancel := context.WithTimeout(ctx, client.timeout)
		defer cancel()

		_, err := client.catalog.GetGame(callCtx, &pb.GetGameRequest{Id: gameID})
		switch status.Code(err) {
		case codes.OK:
			return true, nil
		case codes.NotFound:
			return false, nil
		default:
			return false, err
		}
	})
	if isOutageOfTheCatalog(err) {
		return false, fmt.Errorf("%w: %w", domain.ErrGameCatalogUnavailable, err)
	}
	return gameExists, err
}

// isOutageOfTheCatalog tells a catalog that cannot answer (down, too slow, or shut out by the
// open circuit breaker) from one that answered with an error: waiting helps only in the first
// case.
func isOutageOfTheCatalog(err error) bool {
	if errors.Is(err, gobreaker.ErrOpenState) || errors.Is(err, gobreaker.ErrTooManyRequests) {
		return true
	}
	switch status.Code(err) {
	// ResourceExhausted is a service that sheds load: it cannot answer now, so the caller is
	// told to repeat later. It does not open the breaker (see the function deciding what counts
	// against the service).
	case codes.Unavailable, codes.DeadlineExceeded, codes.ResourceExhausted:
		return true
	default:
		return false
	}
}

func newCircuitBreaker(settings BreakerSettings, logger *slog.Logger) *gobreaker.CircuitBreaker[bool] {
	return gobreaker.NewCircuitBreaker[bool](gobreaker.Settings{
		Name:     "catalog",
		Interval: settings.Window,
		Timeout:  settings.OpenTimeout,
		ReadyToTrip: func(counts gobreaker.Counts) bool {
			return counts.Requests >= settings.MinRequests &&
				float64(counts.TotalFailures)/float64(counts.Requests) >= settings.FailureRatio
		},
		IsSuccessful: isSuccessfulCall,
		OnStateChange: func(name string, from gobreaker.State, to gobreaker.State) {
			logger.Warn("circuit breaker state changed", "name", name, "from", from.String(), "to", to.String())
		},
	})
}

// isSuccessfulCall decides what counts against the catalog. Only failures of the catalog
// itself do; a client mistake or a caller that gave up say nothing about its health.
func isSuccessfulCall(err error) bool {
	switch status.Code(err) {
	case codes.Unavailable, codes.DeadlineExceeded, codes.Internal:
		return false
	default:
		return true
	}
}
