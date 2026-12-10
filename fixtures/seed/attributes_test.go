package main

import (
	"strings"
	"testing"
)

func TestCheckGameAttributes(t *testing.T) {
	categories := []string{"Economic", "Party"}
	mechanics := []string{"Cooperative"}

	valid := []game{{ID: 1, Name: "A", Categories: []string{"Party"}, Mechanics: []string{"Cooperative"}}, {ID: 2, Name: "B"}}
	if err := checkGameAttributes(valid, categories, mechanics); err != nil {
		t.Errorf("valid games: %v", err)
	}

	invalid := []game{
		{ID: 1, Name: "A", Categories: []string{"party"}},
		{ID: 2, Name: "B", Categories: []string{"Economic"}},
		{ID: 3, Name: "C", Mechanics: []string{"Flying"}},
	}

	err := checkGameAttributes(invalid, categories, mechanics)

	if err == nil {
		t.Fatal("want an error")
	}
	for _, fragment := range []string{`game 1 "A": unknown category "party"`, `game 3 "C": unknown mechanic "Flying"`} {
		if !strings.Contains(err.Error(), fragment) {
			t.Errorf("error %q does not contain %q", err, fragment)
		}
	}
	if strings.Contains(err.Error(), "game 2") {
		t.Errorf("error %q names a valid game", err)
	}
}

func TestCheckGameAttributes_LimitsTheReportedProblems(t *testing.T) {
	var games []game
	for id := int64(1); id <= 50; id++ {
		games = append(games, game{ID: id, Name: "X", Categories: []string{"Nope"}})
	}

	err := checkGameAttributes(games, nil, nil)

	if err == nil || strings.Count(err.Error(), "unknown category") != maxReportedAttributeProblems ||
		!strings.Contains(err.Error(), "50 problems") {
		t.Errorf("error = %v, want the first %d of 50 problems", err, maxReportedAttributeProblems)
	}
}
