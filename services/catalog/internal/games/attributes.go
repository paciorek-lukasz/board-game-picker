package games

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"google.golang.org/genproto/googleapis/rpc/errdetails"

	"github.com/paciorek-lukasz/board-game-picker/services/catalog/internal/domain"
)

// GetGameAttributes returns the categories and mechanics a game may have.
func (s *Service) GetGameAttributes(ctx context.Context) (*domain.GameAttributes, error) {
	attributes, err := s.postgresRepository.GetGameAttributes(ctx)
	if err != nil {
		return nil, toStatusError(err, "failed to get game attributes from storage")
	}
	return attributes, nil
}

// attributeViolations reports the categories and mechanics that are not allowed. A value has to
// be spelled exactly as in the dictionary: nothing is corrected. The dictionary is read only
// when there is something to check.
func (s *Service) attributeViolations(ctx context.Context, categories, mechanics []string) ([]*errdetails.BadRequest_FieldViolation, error) {
	if len(categories) == 0 && len(mechanics) == 0 {
		return nil, nil
	}

	allowed, err := s.GetGameAttributes(ctx)
	if err != nil {
		return nil, err
	}

	var violations []*errdetails.BadRequest_FieldViolation
	for _, checked := range []struct {
		field   string
		values  []string
		allowed []string
	}{
		{field: "categories", values: categories, allowed: allowed.Categories},
		{field: "mechanics", values: mechanics, allowed: allowed.Mechanics},
	} {
		if unknown := valuesNotIn(checked.values, checked.allowed); len(unknown) > 0 {
			violations = append(violations, &errdetails.BadRequest_FieldViolation{
				Field: checked.field,
				Description: fmt.Sprintf("unknown values: %s (GetGameAttributes lists the allowed ones)",
					describeValues(unknown)),
			})
		}
	}

	return violations, nil
}

// checkAttributes is attributeViolations for a request that has nothing else to report.
func (s *Service) checkAttributes(ctx context.Context, categories, mechanics []string) error {
	violations, err := s.attributeViolations(ctx, categories, mechanics)
	if err != nil {
		return err
	}
	if len(violations) > 0 {
		return newBadRequestError(violations)
	}
	return nil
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

// maxReportedValues limits how many unknown values the error message lists.
const maxReportedValues = 10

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
