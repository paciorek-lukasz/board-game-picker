package httpapi

import (
	"crypto/rand"
	"log/slog"
	"net/http"
	"time"
)

const requestIDHeader = "X-Request-Id"

// logRequests gives every request an id, sends it back in X-Request-Id and writes one line about
// the finished request. Only the path is logged: the query and the headers may carry secrets.
func logRequests(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		start := time.Now()
		requestID := rand.Text()
		writer.Header().Set(requestIDHeader, requestID)
		// nothing the gateway says may be kept by a cache: it is personal (profile, shelf, tokens)
		// or about to change
		writer.Header().Set("Cache-Control", "no-store")

		recordedResponse := &statusRecorder{ResponseWriter: writer}
		// deferred: an aborted answer leaves the handlers as a panic, and is logged too
		defer func() {
			attributes := []any{"request_id", requestID, "method", request.Method, "path", request.URL.Path,
				"status", recordedResponse.status(), "duration", time.Since(start)}
			if recordedResponse.caller != nil {
				attributes = append(attributes, "user_id", recordedResponse.caller.UserID, "role", string(recordedResponse.caller.Role))
			}
			if recordedResponse.cause != nil {
				// the full error stays in the log; the client only gets its status
				attributes = append(attributes, "error", recordedResponse.cause.Error())
			}
			logger.Log(request.Context(), logLevel(request.URL.Path, recordedResponse), "http request", attributes...)
		}()

		next.ServeHTTP(recordedResponse, request)
	})
}

// logLevel keeps the frequent and uninteresting lines out of the log: health checks come every
// few seconds, and rejections of a busy gateway can come thousands a second.
func logLevel(path string, response *statusRecorder) slog.Level {
	switch {
	case isHealthCheck(path) || response.rejectedByLimit:
		return slog.LevelDebug
	case response.brokenOff || response.status() >= http.StatusInternalServerError:
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// markCaller tells the logging who sent the request.
func markCaller(writer http.ResponseWriter, caller Caller) {
	if recorder, ok := writer.(*statusRecorder); ok {
		recorder.caller = &caller
	}
}

// markFailureCause tells the logging why the request failed.
func markFailureCause(writer http.ResponseWriter, cause error) {
	if recorder, ok := writer.(*statusRecorder); ok {
		recorder.cause = cause
	}
}

// markRejectedByLimit tells the logging that the request was refused by a limit (too many in
// flight, too many from one client), so that it is not logged as a failure.
func markRejectedByLimit(writer http.ResponseWriter) {
	if recorder, ok := writer.(*statusRecorder); ok {
		recorder.rejectedByLimit = true
	}
}

// statusRecorder remembers the status of the answer.
type statusRecorder struct {
	http.ResponseWriter
	sentStatus      int // 0 until the header is sent
	rejectedByLimit bool
	brokenOff       bool    // the handler failed after the answer had started
	cause           error   // why the request failed, for the log
	caller          *Caller // who sent the request, when it had a valid access token, for the log
}

func (recorder *statusRecorder) WriteHeader(status int) {
	if recorder.sentStatus == 0 {
		recorder.sentStatus = status
	}
	recorder.ResponseWriter.WriteHeader(status)
}

func (recorder *statusRecorder) Write(body []byte) (int, error) {
	if recorder.sentStatus == 0 {
		recorder.sentStatus = http.StatusOK
	}
	return recorder.ResponseWriter.Write(body)
}

// status is what the client gets: net/http sends 200 when a handler writes nothing.
func (recorder *statusRecorder) status() int {
	if recorder.sentStatus == 0 {
		return http.StatusOK
	}
	return recorder.sentStatus
}
