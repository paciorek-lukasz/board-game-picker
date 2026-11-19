package games

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/repository"
)

// storageError translates an error returned by the repository into a gRPC
// status error. internalMsg describes the failed operation and is only used
// for errors that have no more specific code.
func storageError(err error, internalMsg string) error {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return status.Errorf(codes.NotFound, "game not found: %v", err)
	case errors.Is(err, repository.ErrAlreadyExists):
		return status.Errorf(codes.AlreadyExists, "game already exists: %v", err)
	case errors.Is(err, context.DeadlineExceeded):
		return status.Errorf(codes.DeadlineExceeded, "%s: %v", internalMsg, err)
	case errors.Is(err, context.Canceled):
		return status.Errorf(codes.Canceled, "%s: %v", internalMsg, err)
	default:
		return status.Errorf(codes.Internal, "%s: %v", internalMsg, err)
	}
}
