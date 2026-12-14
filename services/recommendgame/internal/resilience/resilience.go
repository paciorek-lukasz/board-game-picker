// Package resilience holds what the clients of the catalog and users services share: which
// failures count as an outage of the other service, and the circuit breaker that stops calls
// to a service that keeps failing, so that recommendgame does not wait on a dead dependency.
package resilience

import (
	"errors"
	"log/slog"
	"time"

	"github.com/sony/gobreaker/v2"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// BreakerSettings configure a circuit breaker.
type BreakerSettings struct {
	MinRequests  uint32        // the breaker never opens on fewer calls than this in the window
	FailureRatio float64       // opens when failed/all calls in the window reaches it (0-1)
	Window       time.Duration // while closed, the counters are cleared this often
	OpenTimeout  time.Duration // how long the breaker stays open before it lets a trial call through
}

// NewBreaker creates a circuit breaker named after the service it protects. T is the result
// of the protected call.
func NewBreaker[T any](name string, settings BreakerSettings, logger *slog.Logger) *gobreaker.CircuitBreaker[T] {
	return gobreaker.NewCircuitBreaker[T](gobreaker.Settings{
		Name:     name,
		Interval: settings.Window,
		Timeout:  settings.OpenTimeout,
		ReadyToTrip: func(counts gobreaker.Counts) bool {
			return counts.Requests >= settings.MinRequests &&
				float64(counts.TotalFailures)/float64(counts.Requests) >= settings.FailureRatio
		},
		IsSuccessful: IsSuccessfulCall,
		OnStateChange: func(name string, from gobreaker.State, to gobreaker.State) {
			logger.Warn("circuit breaker state changed", "name", name, "from", from.String(), "to", to.String())
		},
	})
}

// IsOutage tells a service that cannot answer (down, too slow, or shut out by the open circuit
// breaker) from one that answered with an error: waiting helps only in the first case.
func IsOutage(err error) bool {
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

// IsSuccessfulCall decides what counts against the other service. Only its own failures do; a
// mistake of the caller or a caller that gave up say nothing about its health.
func IsSuccessfulCall(err error) bool {
	switch status.Code(err) {
	case codes.Unavailable, codes.DeadlineExceeded, codes.Internal:
		return false
	default:
		return true
	}
}
