package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/repository"
)

// statusErrorWithCause is what the client and the server logs see differently:
//   - gRPC sends the client only the status (code + safe, fixed message),
//     because grpc-go uses GRPCStatus() when it exists;
//   - Error() and Unwrap() keep the full cause (SQL text, hosts, ...) for logs.
type statusErrorWithCause struct {
	status    *status.Status
	operation string
	cause     error
}

func (statusError *statusErrorWithCause) Error() string {
	return fmt.Sprintf("%s: %v", statusError.operation, statusError.cause)
}
func (statusError *statusErrorWithCause) Unwrap() error              { return statusError.cause }
func (statusError *statusErrorWithCause) GRPCStatus() *status.Status { return statusError.status }

// toStatusError translates an error returned by the repository into a gRPC status error.
// operation describes the failed operation (used in logs only); the client never receives
// text coming from the underlying error.
func toStatusError(err error, operation string) error {
	var code codes.Code
	var clientMessage string

	switch {
	case errors.Is(err, repository.ErrNotFound):
		code, clientMessage = codes.NotFound, "user not found"
	case errors.Is(err, repository.ErrAlreadyExists):
		code, clientMessage = codes.AlreadyExists, "a user with this username already exists"
	case errors.Is(err, repository.ErrUserArchived):
		code, clientMessage = codes.FailedPrecondition, "user is archived"
	case errors.Is(err, context.DeadlineExceeded):
		code, clientMessage = codes.DeadlineExceeded, "request timed out"
	case errors.Is(err, context.Canceled):
		code, clientMessage = codes.Canceled, "request canceled"
	default:
		code, clientMessage = codes.Internal, "internal error"
	}

	return &statusErrorWithCause{status: status.New(code, clientMessage), operation: operation, cause: err}
}

const catalogCheckOperation = "check game in catalog"

// toCatalogCheckError translates a failed check of a game. An outage of the catalog is
// Unavailable (the call can be repeated, nothing was stored); anything else is unexpected and
// would not go away by waiting, so it is Internal. The client sees a fixed message in both
// cases, the cause is only in the logs.
func toCatalogCheckError(err error) error {
	if errors.Is(err, domain.ErrGameCatalogUnavailable) {
		return &statusErrorWithCause{
			status:    status.New(codes.Unavailable, "game catalog is unavailable, try again later"),
			operation: catalogCheckOperation,
			cause:     err,
		}
	}
	return &statusErrorWithCause{status: status.New(codes.Internal, "internal error"), operation: catalogCheckOperation, cause: err}
}

// newBadRequestError builds a status error whose message lists every violation and whose
// details carry them as a standard errdetails.BadRequest, so that a client can read them.
func newBadRequestError(code codes.Code, violations []*errdetails.BadRequest_FieldViolation) error {
	descriptions := make([]string, 0, len(violations))
	for _, violation := range violations {
		descriptions = append(descriptions, violation.GetDescription())
	}

	statusWithoutDetails := status.New(code, strings.Join(descriptions, "; "))
	statusWithDetails, err := statusWithoutDetails.WithDetails(&errdetails.BadRequest{FieldViolations: violations})
	if err != nil { // only when the code is OK, which does not happen here
		return statusWithoutDetails.Err()
	}
	return statusWithDetails.Err()
}
