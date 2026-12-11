package service

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"google.golang.org/genproto/googleapis/rpc/errdetails"

	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
)

// validateRandomGameRequest checks a request without changing it and reports every problem.
func validateRandomGameRequest(request *domain.RandomGameRequest) error {
	if request == nil {
		return missingRequestError()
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

// maxAverageRating is the top of the rating scale of the catalog.
const maxAverageRating = 10

// maxReportedValues limits how many unknown values an error message lists.
const maxReportedValues = 10

func missingRequestError() error {
	return newBadRequestError([]*errdetails.BadRequest_FieldViolation{{Field: "request", Description: "missing request"}})
}

// recommendationViolations checks what can be checked without asking the catalog.
func recommendationViolations(request *domain.RecommendationRequest) []*errdetails.BadRequest_FieldViolation {
	var violations []*errdetails.BadRequest_FieldViolation
	addViolation := func(field, description string) {
		violations = append(violations, &errdetails.BadRequest_FieldViolation{Field: field, Description: description})
	}

	if request.UserID <= 0 {
		addViolation("user_id", fmt.Sprintf("user_id is required and must be greater than 0, got %d", request.UserID))
	}
	for _, condition := range []struct {
		field string
		value *int32
	}{
		{"criteria.players_count", request.PlayersCount},
		{"criteria.playing_time_max", request.PlayingTimeMax},
		{"criteria.min_age", request.MinAge},
	} {
		if condition.value != nil && *condition.value < 1 {
			addViolation(condition.field, fmt.Sprintf("must be at least 1, got %d (leave it unset for no condition)", *condition.value))
		}
	}
	// written so that NaN, which is neither below nor above anything, is rejected too
	if average := request.MinBayesAverage; average != nil && !(*average >= 0 && *average <= maxAverageRating) {
		addViolation("criteria.min_bayes_average", fmt.Sprintf("must be from 0 to %d, got %v", maxAverageRating, *average))
	}

	return violations
}

// the rating scale of the users service
const (
	lowestRating  = 1
	highestRating = 10
)

// validateBasedOnRatingsRequest checks a request without changing it and reports every problem.
func validateBasedOnRatingsRequest(request *domain.BasedOnRatingsRequest) error {
	if request == nil {
		return missingRequestError()
	}

	var violations []*errdetails.BadRequest_FieldViolation
	addViolation := func(field, description string) {
		violations = append(violations, &errdetails.BadRequest_FieldViolation{Field: field, Description: description})
	}

	if request.UserID <= 0 {
		addViolation("user_id", fmt.Sprintf("user_id is required and must be greater than 0, got %d", request.UserID))
	}
	if rating := request.MinRating; rating != nil && (*rating < lowestRating || *rating > highestRating) {
		addViolation("min_rating", fmt.Sprintf("min_rating must be from %d to %d, got %d (leave it unset for %d)",
			lowestRating, highestRating, *rating, defaultMinRating))
	}

	if len(violations) == 0 {
		return nil
	}
	return newBadRequestError(violations)
}

func valuesNotIn(values, allowed []string) []string {
	var unknown []string
	for _, value := range values {
		if !slices.Contains(allowed, value) {
			unknown = append(unknown, value)
		}
	}
	return unknown
}

func describeValues(values []string) string {
	shown := values[:min(len(values), maxReportedValues)]

	quoted := make([]string, len(shown))
	for position, value := range shown {
		quoted[position] = strconv.Quote(value)
	}

	described := strings.Join(quoted, ", ")
	if len(values) > len(shown) {
		described += ", ..."
	}
	return described
}
