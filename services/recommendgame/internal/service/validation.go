package service

import (
	"fmt"

	"google.golang.org/genproto/googleapis/rpc/errdetails"

	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
)

// validateRandomGameRequest checks a request without changing it and reports every problem.
func validateRandomGameRequest(request *domain.RandomGameRequest) error {
	if request == nil {
		return newBadRequestError([]*errdetails.BadRequest_FieldViolation{{Field: "request", Description: "missing request"}})
	}

	var violations []*errdetails.BadRequest_FieldViolation
	addViolation := func(field, description string) {
		violations = append(violations, &errdetails.BadRequest_FieldViolation{Field: field, Description: description})
	}

	if request.UserID <= 0 {
		addViolation("user_id", fmt.Sprintf("user_id is required and must be greater than 0, got %d", request.UserID))
	}
	if request.PlayersCount != nil && *request.PlayersCount < 1 {
		addViolation("players_count", fmt.Sprintf("players_count must be at least 1, got %d (leave it unset for any number)", *request.PlayersCount))
	}
	if request.PlayingTimeMax != nil && *request.PlayingTimeMax < 1 {
		addViolation("playing_time_max", fmt.Sprintf("playing_time_max must be at least 1 minute, got %d (leave it unset for any length)", *request.PlayingTimeMax))
	}

	if len(violations) == 0 {
		return nil
	}
	return newBadRequestError(violations)
}
