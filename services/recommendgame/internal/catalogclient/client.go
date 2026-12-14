// Package catalogclient talks to the catalog service. It fetches games for recommendgame.
// Calls have a timeout, a transient failure is retried, and a circuit breaker stops calls to a
// catalog that keeps failing, so that recommendgame does not wait on a dead dependency.
package catalogclient

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"time"

	"github.com/sony/gobreaker/v2"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"

	pb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/resilience"
)

// retryServiceConfig makes gRPC retry the reads (safe to repeat) up to 3 times
// when the catalog is Unavailable
// or too busy to take the call (ResourceExhausted). Waits grow from 50 ms to 200 ms, each randomised (jitter) by
// gRPC so that many instances do not retry at the same moment. The whole call still has to fit
// in Settings.Timeout. Answers such as InvalidArgument, and DeadlineExceeded, are never retried.
const retryServiceConfig = `{
  "methodConfig": [{
    "name": [
      {"service": "catalog.CatalogService", "method": "GetGames"},
      {"service": "catalog.CatalogService", "method": "GetGameAttributes"}
    ],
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
	Timeout time.Duration // limit of one call, retries included
	UseTLS  bool          // TLS with the system root certificates; plaintext otherwise
	Breaker resilience.BreakerSettings
}

type gamesPage struct {
	games []domain.Game
	total int64
}

type Client struct {
	connection *grpc.ClientConn
	catalog    pb.CatalogServiceClient
	breaker    *gobreaker.CircuitBreaker[any] // one for all calls: they share the same catalog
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
		breaker:    resilience.NewBreaker[any]("catalog", settings.Breaker, logger),
		timeout:    settings.Timeout,
	}, nil
}

func (client *Client) Close() error { return client.connection.Close() }

// GetGames returns the games that match the query and the number of all matching games before
// the limit. For the errors see call.
func (client *Client) GetGames(ctx context.Context, query domain.GameQuery) ([]domain.Game, int64, error) {
	page, err := call(ctx, client, "get games", func(callCtx context.Context) (gamesPage, error) {
		response, err := client.catalog.GetGames(callCtx, toProtoRequest(query))
		if err != nil {
			return gamesPage{}, err
		}
		return gamesPage{games: toDomainGames(response.GetGames()), total: response.GetTotal()}, nil
	})
	if err != nil {
		return nil, 0, err
	}
	return page.games, page.total, nil
}

// GetGameAttributes returns the categories and mechanics a game may have. For the errors see call.
func (client *Client) GetGameAttributes(ctx context.Context) (domain.GameAttributes, error) {
	return call(ctx, client, "get game attributes", func(callCtx context.Context) (domain.GameAttributes, error) {
		response, err := client.catalog.GetGameAttributes(callCtx, &pb.GetGameAttributesRequest{})
		if err != nil {
			return domain.GameAttributes{}, err
		}
		return domain.GameAttributes{Categories: response.GetCategories(), Mechanics: response.GetMechanics()}, nil
	})
}

// call runs one read of the catalog through the circuit breaker and with the timeout. When the
// catalog is down, timed out or the breaker is open, the error wraps domain.ErrCatalogUnavailable;
// any other error is an answer the catalog gave that this client cannot use (for example a
// rejected request), and keeps its gRPC status.
func call[T any](ctx context.Context, client *Client, operation string, read func(context.Context) (T, error)) (T, error) {
	var empty T

	answer, err := client.breaker.Execute(func() (any, error) {
		callCtx, cancel := context.WithTimeout(ctx, client.timeout)
		defer cancel()

		return read(callCtx)
	})
	if resilience.IsOutage(err) {
		return empty, fmt.Errorf("%w: %w", domain.ErrCatalogUnavailable, err)
	}
	if err != nil {
		return empty, fmt.Errorf("%s from the catalog: %w", operation, err)
	}
	return answer.(T), nil
}
