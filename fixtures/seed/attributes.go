package main

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

// maxReportedAttributeProblems limits how many unknown values the error message lists.
const maxReportedAttributeProblems = 10

// checkGameAttributes rejects games with a category or mechanic that is not in the dictionary of
// the catalog, so that the seed cannot store values the catalog service itself would refuse.
func checkGameAttributes(games []game, allowedCategories, allowedMechanics []string) error {
	var problems []string
	for _, checked := range games {
		for _, category := range checked.Categories {
			if !slices.Contains(allowedCategories, category) {
				problems = append(problems, fmt.Sprintf("game %d %q: unknown category %q", checked.ID, checked.Name, category))
			}
		}
		for _, mechanic := range checked.Mechanics {
			if !slices.Contains(allowedMechanics, mechanic) {
				problems = append(problems, fmt.Sprintf("game %d %q: unknown mechanic %q", checked.ID, checked.Name, mechanic))
			}
		}
	}

	if len(problems) == 0 {
		return nil
	}
	shown := problems[:min(len(problems), maxReportedAttributeProblems)]
	return fmt.Errorf("the fixture does not match the dictionaries of the catalog (%d problems): %s",
		len(problems), strings.Join(shown, "; "))
}

// readNames returns the single text column of a query.
func readNames(ctx context.Context, tx pgx.Tx, query string) ([]string, error) {
	rows, err := tx.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// checkAgainstDictionaries reads the dictionaries of the catalog database and checks the games.
func checkAgainstDictionaries(ctx context.Context, tx pgx.Tx, games []game) error {
	categories, err := readNames(ctx, tx, `select name from game_categories`)
	if err != nil {
		return fmt.Errorf("read categories (apply the catalog migrations first): %w", err)
	}
	mechanics, err := readNames(ctx, tx, `select name from game_mechanics`)
	if err != nil {
		return fmt.Errorf("read mechanics (apply the catalog migrations first): %w", err)
	}
	return checkGameAttributes(games, categories, mechanics)
}
