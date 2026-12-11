package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/protoadapt"

	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
)

const errorDomain = "recommendgame"

// statusErrorWithCause is what the client and the server logs see differently:
//   - gRPC sends the client only the status (code + safe, fixed message),
//     because grpc-go uses GRPCStatus() when it exists;
//   - Error() and Unwrap() keep the full cause (hosts, ...) for logs.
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

// toDependencyError translates a failed call to the users or catalog service. ctx is the context
// of the request, which tells whether the whole time budget ran out. operation describes the
// failed step (used in logs only); the client never receives text coming from the error.
func toDependencyError(ctx context.Context, err error, operation string) error {
	var code codes.Code
	var clientMessage string

	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		code, clientMessage = codes.DeadlineExceeded, "request timed out"
	case errors.Is(ctx.Err(), context.Canceled):
		code, clientMessage = codes.Canceled, "request canceled"
	case errors.Is(err, domain.ErrUserNotFound):
		code, clientMessage = codes.NotFound, "user not found"
	case errors.Is(err, domain.ErrUsersUnavailable):
		code, clientMessage = codes.Unavailable, "the users service is unavailable, try again later"
	case errors.Is(err, domain.ErrCatalogUnavailable):
		code, clientMessage = codes.Unavailable, "the catalog service is unavailable, try again later"
	default:
		code, clientMessage = codes.Internal, "internal error"
	}

	return &statusErrorWithCause{status: status.New(code, clientMessage), operation: operation, cause: err}
}

// newBadRequestError builds an INVALID_ARGUMENT status error whose message lists every
// violation and whose details carry them as a standard errdetails.BadRequest.
func newBadRequestError(violations []*errdetails.BadRequest_FieldViolation) error {
	descriptions := make([]string, len(violations))
	for position, violation := range violations {
		descriptions[position] = violation.GetField() + ": " + violation.GetDescription()
	}

	return statusErrorWithDetail(codes.InvalidArgument, strings.Join(descriptions, "; "),
		&errdetails.BadRequest{FieldViolations: violations})
}

func noOwnedGamesError() error {
	return statusErrorWithDetail(codes.NotFound, "no owned games on the shelf",
		&errdetails.ErrorInfo{Reason: "NO_OWNED_GAMES", Domain: errorDomain})
}

func noMatchingGamesError(ownedCount int, request *domain.RandomGameRequest) error {
	metadata := map[string]string{"owned_games": strconv.Itoa(ownedCount)}
	var conditions []string

	if request.PlayersCount != nil {
		metadata["players_count"] = strconv.Itoa(int(*request.PlayersCount))
		conditions = append(conditions, fmt.Sprintf("%d players", *request.PlayersCount))
	}
	if request.PlayingTimeMax != nil {
		metadata["playing_time_max"] = strconv.Itoa(int(*request.PlayingTimeMax))
		conditions = append(conditions, fmt.Sprintf("at most %d minutes", *request.PlayingTimeMax))
	}

	ownedGames := "owned games"
	if ownedCount == 1 {
		ownedGames = "owned game"
	}
	message := fmt.Sprintf("none of your %d %s is a base game", ownedCount, ownedGames)
	if len(conditions) > 0 {
		message = fmt.Sprintf("none of your %d %s meets the conditions: %s", ownedCount, ownedGames, strings.Join(conditions, ", "))
	}

	return statusErrorWithDetail(codes.NotFound, message,
		&errdetails.ErrorInfo{Reason: "NO_MATCHING_GAMES", Domain: errorDomain, Metadata: metadata})
}

func notEnoughRatingsError(likedCount int, minRating int32) error {
	missing := minLikedGames - likedCount
	games := "games"
	if missing == 1 {
		games = "game"
	}
	message := fmt.Sprintf("rate %d more %s at least %d: recommendations need %d such games, you have %d",
		missing, games, minRating, minLikedGames, likedCount)

	return statusErrorWithDetail(codes.FailedPrecondition, message, &errdetails.ErrorInfo{
		Reason: "NOT_ENOUGH_RATINGS",
		Domain: errorDomain,
		Metadata: map[string]string{
			"liked_games":    strconv.Itoa(likedCount),
			"required_games": strconv.Itoa(minLikedGames),
			"min_rating":     strconv.Itoa(int(minRating)),
		},
	})
}

func statusErrorWithDetail(code codes.Code, message string, detail protoadapt.MessageV1) error {
	statusWithoutDetails := status.New(code, message)

	statusWithDetails, err := statusWithoutDetails.WithDetails(detail)
	if err != nil {
		return statusWithoutDetails.Err()
	}
	return statusWithDetails.Err()
}
