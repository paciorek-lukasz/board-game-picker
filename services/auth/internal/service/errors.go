package service

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/domain"
)

// statusErrorWithCause sends the client only the status (code and a safe message), while
// Error() and Unwrap() keep the full cause for the logs.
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

// toStatusError translates a failure of a dependency. The errors that mean something special
// to one operation are handled there.
func toStatusError(err error, operation string) error {
	code, clientMessage := codes.Internal, "internal error"
	var invalidInput *domain.InvalidInputError
	switch {
	case errors.As(err, &invalidInput):
		code, clientMessage = codes.InvalidArgument, invalidInput.Message
	case errors.Is(err, domain.ErrUsersUnavailable):
		code, clientMessage = codes.Unavailable, "users service is unavailable, try again later"
	case errors.Is(err, context.DeadlineExceeded):
		code, clientMessage = codes.DeadlineExceeded, "request timed out"
	case errors.Is(err, context.Canceled):
		code, clientMessage = codes.Canceled, "request canceled"
	}
	return &statusErrorWithCause{status: status.New(code, clientMessage), operation: operation, cause: err}
}

func internalError(operation string, err error) error {
	return &statusErrorWithCause{status: status.New(codes.Internal, "internal error"), operation: operation, cause: err}
}
