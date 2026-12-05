package service

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/repository"
)

// ensureGameExists asks the catalog about the game. When the catalog cannot answer, the call
// fails (Unavailable for an outage, Internal for anything unexpected): the game may exist, so
// nothing is stored. When the game is missing, the user is looked up as well, so that the
// client learns about every problem at once.
func (service *Service) ensureGameExists(ctx context.Context, ref domain.UserRef, gameID int64) error {
	gameExists, err := service.gameChecker.GameExists(ctx, gameID)
	if err != nil {
		if ctx.Err() != nil { // the caller gave up: the catalog is not to blame
			return toStatusError(ctx.Err(), catalogCheckOperation)
		}
		return toCatalogCheckError(err)
	}
	if gameExists {
		return nil
	}

	violations := []*errdetails.BadRequest_FieldViolation{{
		Field:       "item.game_id",
		Description: fmt.Sprintf("game %d does not exist in the catalog", gameID),
	}}
	code := codes.InvalidArgument

	// The lookup only makes the answer fuller: when it fails, the game problem is still reported.
	if userViolation, userCode, found := service.describeUserProblem(ctx, ref); found {
		violations = append([]*errdetails.BadRequest_FieldViolation{userViolation}, violations...)
		code = userCode
	}

	return newBadRequestError(code, violations)
}

// describeUserProblem reports whether the user is missing or archived (and the matching code).
func (service *Service) describeUserProblem(ctx context.Context, ref domain.UserRef) (*errdetails.BadRequest_FieldViolation, codes.Code, bool) {
	user, err := service.userRepository.GetUser(ctx, ref)
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return &errdetails.BadRequest_FieldViolation{Field: "user", Description: "user not found"}, codes.NotFound, true
	case err == nil && !user.IsActive:
		return &errdetails.BadRequest_FieldViolation{Field: "user", Description: "user is archived"}, codes.FailedPrecondition, true
	default:
		return nil, codes.OK, false
	}
}
