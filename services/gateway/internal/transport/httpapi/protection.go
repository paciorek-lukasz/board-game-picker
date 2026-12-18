package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/paciorek-lukasz/board-game-picker/services/gateway/internal/limiter"
)

// retryAfterBusy is the Retry-After, in seconds, of a request rejected because too many are in
// flight: places free up as soon as requests finish.
const retryAfterBusy = "1"

// limitInFlight bounds how many requests are served at the same time, which bounds the memory the
// gateway needs. A request over the limit is rejected at once, before any handler sees it:
// waiting would only keep its memory in use. Health checks are not counted, so that a busy gateway
// is not restarted as a dead one.
func limitInFlight(maxInFlight int, next http.Handler) http.Handler {
	places := limiter.New(maxInFlight)

	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if isHealthCheck(request.URL.Path) {
			next.ServeHTTP(writer, request)
			return
		}
		release, ok := places.TryAcquire()
		if !ok {
			markRejectedByLimit(writer)
			writer.Header().Set("Retry-After", retryAfterBusy)
			writeProblem(writer, newProblem(http.StatusServiceUnavailable, "the service is busy, try again in a moment"))
			return
		}
		defer release()

		next.ServeHTTP(writer, request)
	})
}

// recoverPanics turns a panic of a handler into a 500 answer instead of a dropped connection.
func recoverPanics(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}
			// net/http's own way to abort an answer, not a fault to report
			if recovered == http.ErrAbortHandler {
				panic(recovered)
			}
			logger.ErrorContext(request.Context(), "panic in http handler",
				"request_id", writer.Header().Get(requestIDHeader), "path", request.URL.Path,
				"panic", recovered, "stack", string(debug.Stack()))
			// an answer that has started cannot be replaced by a problem; dropping the
			// connection is the only way left to tell the client that it is not complete
			if response, ok := writer.(*statusRecorder); ok && response.sentStatus != 0 {
				response.brokenOff = true
				panic(http.ErrAbortHandler)
			}
			writeProblem(writer, newProblem(http.StatusInternalServerError, ""))
		}()

		next.ServeHTTP(writer, request)
	})
}

// limitRequestTime ends the request, and with it every call of a service made for it, after the
// given time.
func limitRequestTime(timeout time.Duration, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		ctx, cancel := context.WithTimeout(request.Context(), timeout)
		defer cancel()
		next.ServeHTTP(writer, request.WithContext(ctx))
	})
}
