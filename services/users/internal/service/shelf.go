package service

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/repository"
)

func (service *Service) GetShelf(ctx context.Context, request *domain.GetShelfRequest) (*domain.GetShelfResponse, error) {
	if request == nil {
		return nil, invalidArgument("missing request")
	}

	ref, err := validateUserRef(request.Ref)
	if err != nil {
		return nil, err
	}
	if err := validatePaging(request.Limit, request.Offset); err != nil {
		return nil, err
	}
	// an empty section means the whole shelf
	if request.Section != "" {
		if err := validateShelfSection(request.Section); err != nil {
			return nil, err
		}
	}

	shelfPage, total, err := service.userRepository.GetShelf(ctx, ref, &repository.ShelfFilters{
		Section: request.Section, Limit: request.Limit, Offset: request.Offset,
	})
	if err != nil {
		return nil, toStatusError(err, "failed to get shelf from storage")
	}

	return &domain.GetShelfResponse{Items: shelfPage, Total: total}, nil
}

const (
	maxShelfNotesLength = 1000
	maxRating           = 10
)

// AddToShelf puts a game into a section of the user's shelf or changes the item that is
// already there. Fields left nil keep their stored value; Rating 0 and empty Notes clear it.
func (service *Service) AddToShelf(ctx context.Context, ref domain.UserRef, section domain.ShelfSection, input *domain.ShelfItemInput) (*domain.ShelfItem, error) {
	normalizedRef, err := validateUserRef(ref)
	if err != nil {
		return nil, err
	}
	if err := validateShelfSection(section); err != nil {
		return nil, err
	}
	if input == nil {
		return nil, invalidArgument("missing item")
	}
	if input.GameID <= 0 {
		return nil, invalidArgument("invalid game id")
	}
	if input.Rating != nil && (*input.Rating < 0 || *input.Rating > maxRating) {
		return nil, invalidArgument("rating must be between 1 and 10 (0 clears it)")
	}
	if input.Notes != nil {
		if err := validateMultiLineText("notes", *input.Notes, maxShelfNotesLength); err != nil {
			return nil, err
		}
	}

	if err := service.ensureGameExists(ctx, normalizedRef, input.GameID); err != nil {
		return nil, err
	}

	storedItem, err := service.userRepository.AddToShelf(ctx, normalizedRef, section, input)
	if err != nil {
		return nil, toStatusError(err, "failed to add game to the shelf in storage")
	}

	return storedItem, nil
}

// RemoveFromShelf takes a game off the shelf. The result is true only when the game was there.
func (service *Service) RemoveFromShelf(ctx context.Context, ref domain.UserRef, gameID int64) (bool, error) {
	normalizedRef, err := validateUserRef(ref)
	if err != nil {
		return false, err
	}
	if gameID <= 0 {
		return false, invalidArgument("invalid game id")
	}

	removed, err := service.userRepository.RemoveFromShelf(ctx, normalizedRef, gameID)
	if err != nil {
		return false, toStatusError(err, "failed to remove game from the shelf in storage")
	}

	return removed, nil
}

// ensureGameExists asks the catalog about the game. When the catalog cannot answer, the call
// fails with Unavailable: the game may exist, so nothing is stored. When the game is missing,
// the user is looked up as well, so that the client learns about every problem at once.
func (service *Service) ensureGameExists(ctx context.Context, ref domain.UserRef, gameID int64) error {
	gameExists, err := service.gameChecker.GameExists(ctx, gameID)
	if err != nil {
		if ctx.Err() != nil {
			return toStatusError(ctx.Err(), "check game in catalog")
		}
		return &statusErrorWithCause{
			status:    status.New(codes.Unavailable, "game catalog is unavailable, try again later"),
			operation: "check game in catalog",
			cause:     err,
		}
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
