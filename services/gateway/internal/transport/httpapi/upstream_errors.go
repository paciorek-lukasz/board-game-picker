package httpapi

import (
	"math"
	"net/http"
	"strconv"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/gateway/internal/upstream"
)

// Retry-After, in seconds, of the answers that tell the client to try again (ADR 0004). A busy
// service is ready again in a moment; one that cannot answer needs longer.
const (
	retryAfterBusyService        = "1"
	retryAfterUnavailableService = "5"
)

// writeUpstreamProblem answers a failed call of a service. What a service says about a mistake of
// the client is passed on; what it says about its own failure is only logged, because it may
// reveal how the system is built.
func writeUpstreamProblem(writer http.ResponseWriter, callErr error) {
	failure := status.Convert(callErr)
	httpStatus := httpStatusOf(failure.Code())
	markFailureCause(writer, callErr)

	problem := newProblem(httpStatus, "")
	if httpStatus < http.StatusInternalServerError {
		problem.Detail = failure.Message()
		problem.Errors, problem.Reason = detailsOf(failure)
	}
	switch failure.Code() {
	case codes.ResourceExhausted:
		writer.Header().Set("Retry-After", retryAfterBusyService)
	case codes.Unavailable:
		retryAfter := retryAfterUnavailableService
		if wait, breakerOpen := upstream.RetryAfter(callErr); breakerOpen {
			retryAfter = strconv.Itoa(int(math.Ceil(wait.Seconds())))
		}
		writer.Header().Set("Retry-After", retryAfter)
	}
	writeProblem(writer, problem)
}

// statusClientClosedRequest is what nginx calls a request the client gave up on. Nobody reads the
// answer, but it keeps a client that left from being logged as a failure of the gateway.
const statusClientClosedRequest = 499

// writeDependencyProblem answers a failed call that the gateway makes for itself, not on behalf of
// a mistake of the client in the request, such as the games of a shelf. What the service calls a
// mistake there is the gateway's fault: 502, with nothing of the service's message.
func writeDependencyProblem(writer http.ResponseWriter, callErr error) {
	switch status.Code(callErr) {
	case codes.InvalidArgument, codes.NotFound, codes.AlreadyExists, codes.FailedPrecondition,
		codes.PermissionDenied, codes.Unauthenticated:
		markFailureCause(writer, callErr)
		writeProblem(writer, newProblem(http.StatusBadGateway, ""))
	default:
		writeUpstreamProblem(writer, callErr)
	}
}

func httpStatusOf(code codes.Code) int {
	switch code {
	case codes.InvalidArgument:
		return http.StatusBadRequest
	case codes.Unauthenticated:
		return http.StatusUnauthorized
	case codes.PermissionDenied:
		return http.StatusForbidden
	case codes.NotFound:
		return http.StatusNotFound
	case codes.AlreadyExists, codes.FailedPrecondition:
		return http.StatusConflict
	case codes.ResourceExhausted:
		return http.StatusTooManyRequests
	case codes.Unavailable:
		return http.StatusServiceUnavailable
	case codes.DeadlineExceeded:
		return http.StatusGatewayTimeout
	case codes.Canceled:
		return statusClientClosedRequest
	default:
		return http.StatusInternalServerError
	}
}

// detailsOf reads the fields a service complained about (google.rpc.BadRequest) and the machine
// readable reason of its refusal (google.rpc.ErrorInfo) from the details of its error.
func detailsOf(failure *status.Status) (fieldErrors []FieldError, reason string) {
	for _, detail := range failure.Details() {
		switch knownDetail := detail.(type) {
		case *errdetails.BadRequest:
			for _, violation := range knownDetail.GetFieldViolations() {
				fieldErrors = append(fieldErrors, FieldError{Field: violation.GetField(), Message: violation.GetDescription()})
			}
		case *errdetails.ErrorInfo:
			reason = knownDetail.GetReason()
		}
	}
	return fieldErrors, reason
}
