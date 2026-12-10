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
	if len(attributes.Categories) != 20 || len(attributes.Mechanics) != 18 {
		t.Errorf("got %d categories and %d mechanics, want 20 and 18", len(attributes.Categories), len(attributes.Mechanics))
	}
	if !slices.IsSorted(attributes.Categories) || !slices.IsSorted(attributes.Mechanics) {
		t.Errorf("lists are not sorted by name: %v / %v", attributes.Categories, attributes.Mechanics)
	}
	if !slices.Contains(attributes.Categories, "Economic") || !slices.Contains(attributes.Mechanics, "Deck Building") {
		t.Errorf("known values are missing: %v / %v", attributes.Categories, attributes.Mechanics)
	}
}
