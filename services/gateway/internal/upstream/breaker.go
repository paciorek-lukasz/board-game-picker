package upstream

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/sony/gobreaker/v2"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// halfOpenRetryAfter is how long to wait when the breaker lets only trial calls through: they
// are over in a moment.
const halfOpenRetryAfter = time.Second

// callThroughBreaker makes every call of a connection run with the timeout, under the circuit
// breaker. The retries of gRPC happen inside the call, so the timeout covers them and the breaker
// counts one call, not one attempt.
func callThroughBreaker(name string, settings Settings, logger *slog.Logger) grpc.UnaryClientInterceptor {
	breaker := gobreaker.NewCircuitBreaker[struct{}](gobreaker.Settings{
		Name:     name,
		Interval: settings.Breaker.Window,
		Timeout:  settings.Breaker.OpenTimeout,
		ReadyToTrip: func(counts gobreaker.Counts) bool {
			return counts.Requests >= settings.Breaker.MinRequests &&
				float64(counts.TotalFailures)/float64(counts.Requests) >= settings.Breaker.FailureRatio
		},
		IsSuccessful: isSuccessfulCall,
		OnStateChange: func(breakerName string, from gobreaker.State, to gobreaker.State) {
			logger.Warn("circuit breaker state changed", "name", breakerName, "from", from.String(), "to", to.String())
		},
	})

	return func(ctx context.Context, method string, request, reply any, connection *grpc.ClientConn,
		invoker grpc.UnaryInvoker, options ...grpc.CallOption) error {
		_, err := breaker.Execute(func() (struct{}, error) {
			callContext, cancel := context.WithTimeout(ctx, settings.CallTimeout)
			defer cancel()
			err := invoker(callContext, method, request, reply, connection, options...)
			if err != nil {
				if cause := endOfCaller(ctx); cause != nil {
					return struct{}{}, &callerGaveUpError{cause: cause}
				}
			}
			return struct{}{}, err
		})
		switch {
		case errors.Is(err, gobreaker.ErrOpenState):
			return &breakerOpenError{retryAfter: settings.Breaker.OpenTimeout}
		case errors.Is(err, gobreaker.ErrTooManyRequests):
			return &breakerOpenError{retryAfter: halfOpenRetryAfter}
		}
		return err
	}
}

// isSuccessfulCall decides what counts against a service. Only its own failures do; a refused
// value, a busy service or a caller that gave up say nothing about its health.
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

// callerGaveUpError: the context of the request ended during the call (the client left or the
// request ran out of time), so the call says nothing about the service. For gRPC it is the
// status of the context: DeadlineExceeded or Canceled.
type callerGaveUpError struct{ cause error }

func (gaveUp *callerGaveUpError) Error() string { return "call given up: " + gaveUp.cause.Error() }
func (gaveUp *callerGaveUpError) Unwrap() error { return gaveUp.cause }
func (gaveUp *callerGaveUpError) GRPCStatus() *status.Status {
	return status.FromContextError(gaveUp.cause)
}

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

// breakerOpenError: the call was not made, because the breaker keeps calls away from a service
// that keeps failing. For gRPC it is Unavailable.
type breakerOpenError struct{ retryAfter time.Duration }

func (breakerOpen *breakerOpenError) Error() string {
	return "the service keeps failing, calls to it are switched off for a while"
}
func (breakerOpen *breakerOpenError) GRPCStatus() *status.Status {
	return status.New(codes.Unavailable, breakerOpen.Error())
}

// RetryAfter tells how long a client should wait when the call failed because the breaker is
// open; ok is false for any other error.
func RetryAfter(err error) (wait time.Duration, ok bool) {
	var breakerOpen *breakerOpenError
	if errors.As(err, &breakerOpen) {
		return breakerOpen.retryAfter, true
	}
	return 0, false
}
