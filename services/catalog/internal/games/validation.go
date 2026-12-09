package games

import (
	"fmt"
	"strconv"
	"strings"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
)

const (
	// maxGamesLimit is the largest page GetGames returns; a bigger limit is rejected, not cut.
	maxGamesLimit = 500
	// maxGameIDs is the longest list of ids GetGames accepts. It equals the largest page,
	// so a client can always fetch every requested game in one call.
	maxGameIDs = maxGamesLimit
	// maxReportedBadIDs limits how many offending ids the error message lists.
	maxReportedBadIDs = 5
)

// validateGetGamesRequest checks the paging (limit and offset) and the ids filter of GetGames. Nothing is changed
// or dropped: a request that breaks a rule is rejected with INVALID_ARGUMENT and a message
// listing every problem. Repeated ids are allowed (the game is returned once) and unknown ids
// are not an error.
func validateGetGamesRequest(req *domain.GetGamesRequest) error {
	var violations []*errdetails.BadRequest_FieldViolation

	if req.Limit < 0 {
		violations = append(violations, &errdetails.BadRequest_FieldViolation{
			Field:       "limit",
			Description: fmt.Sprintf("limit must not be negative, got %d (0 means the default page size)", req.Limit),
		})
	}

	if req.Limit > maxGamesLimit {
		violations = append(violations, &errdetails.BadRequest_FieldViolation{
			Field:       "limit",
			Description: fmt.Sprintf("at most %d games per page are allowed, got %d", maxGamesLimit, req.Limit),
		})
	}

	if req.Offset < 0 {
		violations = append(violations, &errdetails.BadRequest_FieldViolation{
			Field:       "offset",
			Description: fmt.Sprintf("offset must not be negative, got %d", req.Offset),
		})
	}

	violations = append(violations, gameIDsViolations(req.IDs)...)

	if len(violations) == 0 {
		return nil
	}

	return newBadRequestError(violations)
}

func gameIDsViolations(ids []int64) []*errdetails.BadRequest_FieldViolation {
	var violations []*errdetails.BadRequest_FieldViolation

	if len(ids) > maxGameIDs {
		violations = append(violations, &errdetails.BadRequest_FieldViolation{
			Field:       "ids",
			Description: fmt.Sprintf("at most %d ids are allowed, got %d", maxGameIDs, len(ids)),
		})
	}

	if notPositive := firstNotPositive(ids, maxReportedBadIDs+1); len(notPositive) > 0 {
		violations = append(violations, &errdetails.BadRequest_FieldViolation{
			Field:       "ids",
			Description: "every id must be greater than 0, got: " + describeIDs(notPositive),
		})
	}

	return violations
}

// firstNotPositive returns up to limit ids that are not greater than 0, in the given order.
func firstNotPositive(ids []int64, limit int) []int64 {
	var found []int64
	for _, id := range ids {
		if id <= 0 {
			found = append(found, id)
			if len(found) == limit {
				break
			}
		}
	}
	return found
}

func describeIDs(ids []int64) string {
	shown := ids
	if len(shown) > maxReportedBadIDs {
		shown = shown[:maxReportedBadIDs]
	}

	texts := make([]string, len(shown))
	for position, id := range shown {
		texts[position] = strconv.FormatInt(id, 10)
	}

	described := strings.Join(texts, ", ")
	if len(ids) > maxReportedBadIDs {
		described += ", ..."
	}
	return described
}

// newBadRequestError builds an INVALID_ARGUMENT status error whose message lists every
// violation and whose details carry them as a standard errdetails.BadRequest.
func newBadRequestError(violations []*errdetails.BadRequest_FieldViolation) error {
	descriptions := make([]string, len(violations))
	for position, violation := range violations {
		descriptions[position] = violation.GetField() + ": " + violation.GetDescription()
	}

	statusWithoutDetails := status.New(codes.InvalidArgument, strings.Join(descriptions, "; "))

	statusWithDetails, err := statusWithoutDetails.WithDetails(&errdetails.BadRequest{FieldViolations: violations})
	if err != nil {
		return statusWithoutDetails.Err()
	}
	return statusWithDetails.Err()
}
