// Package usersclient talks to the users service, where the profiles of the users live.
// Calls have a timeout, a transient failure is retried, and a circuit breaker stops calls to a
// users service that keeps failing, so that auth does not wait on a dead dependency.
package usersclient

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

	pb "github.com/paciorek-lukasz/board-game-picker/proto/users"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/domain"
)

// retryServiceConfig: a read is repeated when users is Unavailable or too busy
// (ResourceExhausted). AddUser is a write: it is repeated only when users was too busy, which
// it answers before storing anything. The whole call has to fit in Settings.Timeout.
const retryServiceConfig = `{
  "methodConfig": [{
    "name": [{"service": "users.UsersService", "method": "GetUser"}],
    "retryPolicy": {
      "maxAttempts": 3,
      "initialBackoff": "0.05s",
      "maxBackoff": "0.2s",
      "backoffMultiplier": 2,
      "retryableStatusCodes": ["UNAVAILABLE", "RESOURCE_EXHAUSTED"]
    }
  }, {
    "name": [{"service": "users.UsersService", "method": "AddUser"}],
    "retryPolicy": {
      "maxAttempts": 3,
      "initialBackoff": "0.05s",
      "maxBackoff": "0.2s",
      "backoffMultiplier": 2,
      "retryableStatusCodes": ["RESOURCE_EXHAUSTED"]
    }
  }]
}`

// Settings configure the connection to the users service.
type Settings struct {
	Address string        // host:port of the users gRPC server
	Timeout time.Duration // limit of one call, retries included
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
	users      pb.UsersServiceClient
	breaker    *gobreaker.CircuitBreaker[*pb.User]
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
		breaker:    newCircuitBreaker(settings.Breaker, logger),
		timeout:    settings.Timeout,
	}, nil
}

func (client *Client) Close() error { return client.connection.Close() }

// AddUser creates a profile. It returns domain.ErrUsernameTaken, a *domain.InvalidInputError
// or domain.ErrUsersUnavailable; after the last one the user may or may not have been stored.
func (client *Client) AddUser(ctx context.Context, username, displayName string) (*domain.Account, error) {
	return client.call(ctx, func(callCtx context.Context) (*pb.User, error) {
		response, err := client.users.AddUser(callCtx, &pb.AddUserRequest{Username: username, DisplayName: displayName})
		return response.GetUser(), err
	})
}

// GetUser returns domain.ErrUserNotFound or domain.ErrUsersUnavailable.
func (client *Client) GetUser(ctx context.Context, userID int64) (*domain.Account, error) {
	return client.getUser(ctx, &pb.GetUserRequest{Selector: &pb.GetUserRequest_Id{Id: userID}})
}

// GetUserByUsername ignores letter case and returns the errors of GetUser.
func (client *Client) GetUserByUsername(ctx context.Context, username string) (*domain.Account, error) {
	return client.getUser(ctx, &pb.GetUserRequest{Selector: &pb.GetUserRequest_Username{Username: username}})
}

func (client *Client) getUser(ctx context.Context, request *pb.GetUserRequest) (*domain.Account, error) {
	return client.call(ctx, func(callCtx context.Context) (*pb.User, error) {
		response, err := client.users.GetUser(callCtx, request)
		return response.GetUser(), err
	})
}

// call runs one RPC with the timeout and the circuit breaker and translates its error.
func (client *Client) call(ctx context.Context, rpc func(context.Context) (*pb.User, error)) (*domain.Account, error) {
	user, err := client.breaker.Execute(func() (*pb.User, error) {
		callCtx, cancel := context.WithTimeout(ctx, client.timeout)
		defer cancel()
		user, err := rpc(callCtx)
		if err != nil {
			if cause := endOfCaller(ctx); cause != nil {
				return nil, &callerGaveUpError{cause: cause}
			}
		}
		return user, err
	})
	if err != nil {
		return nil, translateError(err)
	}
	return &domain.Account{UserID: user.GetId(), Username: user.GetUsername(), IsActive: user.GetIsActive()}, nil
}

// callerGaveUpError: the context of the request ended during the call, so the call says nothing
// about the users service.
type callerGaveUpError struct{ cause error }

func (gaveUp *callerGaveUpError) Error() string { return "call to users: " + gaveUp.cause.Error() }
func (gaveUp *callerGaveUpError) Unwrap() error { return gaveUp.cause }

// endOfCaller tells why the request is over, or nil while it still has time. The deadline is
// compared too: the answer to a call can arrive after the deadline and before the timer of the
// context has marked it as ended.
func endOfCaller(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if deadline, ok := ctx.Deadline(); ok && !time.Now().Before(deadline) {
		return context.DeadlineExceeded
	}
	return nil
}

func translateError(err error) error {
	var gaveUp *callerGaveUpError
	if errors.As(err, &gaveUp) {
		return err
	}
	if errors.Is(err, gobreaker.ErrOpenState) || errors.Is(err, gobreaker.ErrTooManyRequests) {
		return fmt.Errorf("%w: %w", domain.ErrUsersUnavailable, err)
	}
	switch status.Code(err) {
	case codes.AlreadyExists:
		return fmt.Errorf("%w: %w", domain.ErrUsernameTaken, err)
	case codes.NotFound:
		return fmt.Errorf("%w: %w", domain.ErrUserNotFound, err)
	case codes.InvalidArgument:
		return &domain.InvalidInputError{Message: status.Convert(err).Message()}
	case codes.Unavailable, codes.DeadlineExceeded, codes.ResourceExhausted:
		return fmt.Errorf("%w: %w", domain.ErrUsersUnavailable, err)
	default:
		return fmt.Errorf("users service: %w", err)
	}
}

func newCircuitBreaker(settings BreakerSettings, logger *slog.Logger) *gobreaker.CircuitBreaker[*pb.User] {
	return gobreaker.NewCircuitBreaker[*pb.User](gobreaker.Settings{
		Name:     "users",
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

// isSuccessfulCall decides what counts against the users service. Only its own failures do;
// a refused value, a taken name or a busy service say nothing about its health.
func isSuccessfulCall(err error) bool {
	var gaveUp *callerGaveUpError
	if errors.As(err, &gaveUp) {
		return true
	}
	switch status.Code(err) {
	case codes.Unavailable, codes.DeadlineExceeded, codes.Internal:
		return false
	default:
		return true
	}
}
