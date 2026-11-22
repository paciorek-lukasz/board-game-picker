package games

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/repository"
)

// storageStatusError is what the client and the server logs see differently:
//   - gRPC sends the client only the status (code + safe, fixed message),
//     because grpc-go uses GRPCStatus() when it exists;
//   - Error() and Unwrap() keep the full cause (SQL text, hosts, ...) for logs.
type storageStatusError struct {
	status *status.Status
	op     string
	cause  error
}

func (e *storageStatusError) Error() string              { return fmt.Sprintf("%s: %v", e.op, e.cause) }
func (e *storageStatusError) Unwrap() error              { return e.cause }
func (e *storageStatusError) GRPCStatus() *status.Status { return e.status }

// toStatusError translates an error returned by the repository into a gRPC
// status error. op describes the failed operation (used in logs only); the
// client never receives text coming from the underlying error.
func toStatusError(err error, op string) error {
	var code codes.Code
	var message string

	switch {
	case errors.Is(err, repository.ErrNotFound):
		code, message = codes.NotFound, "game not found"
	case errors.Is(err, repository.ErrAlreadyExists):
		code, message = codes.AlreadyExists, "game with this name already exists"
	case errors.Is(err, context.DeadlineExceeded):
		code, message = codes.DeadlineExceeded, "request timed out"
	case errors.Is(err, context.Canceled):
		code, message = codes.Canceled, "request canceled"
	default:
		code, message = codes.Internal, "internal error"
	}

	return &storageStatusError{status: status.New(code, message), op: op, cause: err}
}
