//go:build integration

package postgres

import (
	"context"
	"slices"
	"testing"
)

func TestIntegration_GetGameAttributes(t *testing.T) {
	repo := NewPostgresRepository(newTestPool(t))

	attributes, err := repo.GetGameAttributes(context.Background())

	if err != nil {
		t.Fatalf("GetGameAttributes: %v", err)
	}
	// the real values of BoardGameGeek that the games of the sample catalog use (migration 000004)
	if len(attributes.Categories) != 84 || len(attributes.Mechanics) != 181 {
		t.Errorf("got %d categories and %d mechanics, want 84 and 181", len(attributes.Categories), len(attributes.Mechanics))
	}
	if !slices.IsSorted(attributes.Categories) || !slices.IsSorted(attributes.Mechanics) {
		t.Errorf("lists are not sorted by name: %v / %v", attributes.Categories, attributes.Mechanics)
	}
	// values with an apostrophe, an ampersand and a comma are the ones a badly written migration would break
	for _, category := range []string{"Economic", "Children's Game", "Print & Play"} {
		if !slices.Contains(attributes.Categories, category) {
			t.Errorf("the category %q is missing: %v", category, attributes.Categories)
		}
	}
	for _, mechanic := range []string{"Hand Management", "Prisoner's Dilemma", "Deck, Bag, and Pool Building"} {
		if !slices.Contains(attributes.Mechanics, mechanic) {
			t.Errorf("the mechanic %q is missing: %v", mechanic, attributes.Mechanics)
		}
	}
}
