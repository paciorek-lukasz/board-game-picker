// Package usersclient talks to the users service. It reads the shelf of a user for
// recommendgame. Calls have a timeout, a transient failure is retried, and a circuit breaker
// stops calls to a users service that keeps failing, so that recommendgame does not wait on a
// dead dependency.
package usersclient

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"time"

	"github.com/sony/gobreaker/v2"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	pb "github.com/paciorek-lukasz/board-game-picker/proto/users"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/resilience"
)

// pageSize is the largest page of the shelf the users service returns.
const pageSize = 500

// retryServiceConfig makes gRPC retry GetShelf (a read, so it is safe to repeat) up to 3 times
// when the users service is Unavailable
// or too busy to take the call (ResourceExhausted). Waits grow from 50 ms to 200 ms, each randomised
// (jitter) by gRPC so that many instances do not retry at the same moment. The whole call still
// has to fit in Settings.Timeout. Answers such as NotFound, and DeadlineExceeded, are never
// retried.
const retryServiceConfig = `{
  "methodConfig": [{
    "name": [{"service": "users.UsersService", "method": "GetShelf"}],
    "retryPolicy": {
      "maxAttempts": 3,
      "initialBackoff": "0.05s",
      "maxBackoff": "0.2s",
      "backoffMultiplier": 2,
      "retryableStatusCodes": ["UNAVAILABLE", "RESOURCE_EXHAUSTED"]
    }
  }]
}`

// Settings configure the connection to the users service.
type Settings struct {
	Address string        // host:port of the users gRPC server
	Timeout time.Duration // limit of the call for one page of the shelf, retries included
	UseTLS  bool          // TLS with the system root certificates; plaintext otherwise
	Breaker resilience.BreakerSettings
}

type shelfPage struct {
	items []domain.ShelfItem
	total int64
}

type Client struct {
	connection *grpc.ClientConn
	users      pb.UsersServiceClient
	breaker    *gobreaker.CircuitBreaker[shelfPage]
	timeout    time.Duration
}

// New prepares the client. The connection is established lazily, so the users service does not
// have to be running yet. extraDialOptions come last and can override the defaults (used by
// tests).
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
		return nil, fmt.Errorf("create users client for %s: %w", settings.Address, err)
	}

	return &Client{
		connection: connection,
		users:      pb.NewUsersServiceClient(connection),
		breaker:    resilience.NewBreaker[shelfPage]("users", settings.Breaker, logger),
		timeout:    settings.Timeout,
	}, nil
}

func (client *Client) Close() error { return client.connection.Close() }

// GetShelf returns the whole shelf of the user (or one section of it), reading every page. The
// timeout applies to each page. A user who does not exist is domain.ErrUserNotFound. When the
// users service is down, timed out or the circuit breaker is open, the error wraps
// domain.ErrUsersUnavailable; any other error is an answer the users service gave that this
// client cannot use, and keeps its gRPC status.
func (client *Client) GetShelf(ctx context.Context, userID int64, section domain.ShelfSection) ([]domain.ShelfItem, error) {
	var shelf []domain.ShelfItem

	for {
		page, err := client.getShelfPage(ctx, userID, section, int32(len(shelf)))
		if err != nil {
			return nil, err
		}

		shelf = append(shelf, page.items...)

		// an empty page ends the loop even if the total says more: the shelf shrank meanwhile
		if len(page.items) == 0 || int64(len(shelf)) >= page.total {
			return shelf, nil
		}
	}
}

func (client *Client) getShelfPage(ctx context.Context, userID int64, section domain.ShelfSection, offset int32) (shelfPage, error) {
	page, err := client.breaker.Execute(func() (shelfPage, error) {
		callCtx, cancel := context.WithTimeout(ctx, client.timeout)
		defer cancel()

		response, err := client.users.GetShelf(callCtx, &pb.GetShelfRequest{
			Selector: &pb.GetShelfRequest_Id{Id: userID},
			Section:  toProtoSection(section),
			Limit:    pageSize,
			Offset:   offset,
		})
		if err != nil {
			return shelfPage{}, err
		}
		return shelfPage{items: toDomainItems(response.GetItems()), total: response.GetTotal()}, nil
	})

	switch {
	case resilience.IsOutage(err):
		return shelfPage{}, fmt.Errorf("%w: %w", domain.ErrUsersUnavailable, err)
	case status.Code(err) == codes.NotFound:
		return shelfPage{}, fmt.Errorf("%w: id %d", domain.ErrUserNotFound, userID)
	case err != nil:
		return shelfPage{}, fmt.Errorf("get shelf from the users service: %w", err)
	}
	return page, nil
}
