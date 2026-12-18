package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestCollectDictionary_ListsEachUsedValueOnceInAlphabeticalOrder(t *testing.T) {
	games := []fixtureGame{
		{Categories: []string{"Economic", "Card Game"}, Mechanics: []string{"Set Collection", "Dice Rolling"}},
		{Categories: []string{"Card Game", "Abstract Strategy"}, Mechanics: []string{"Dice Rolling"}},
		{},
	}

	got := collectDictionary(games)

	want := dictionary{
		Categories: []string{"Abstract Strategy", "Card Game", "Economic"},
		Mechanics:  []string{"Dice Rolling", "Set Collection"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("dictionary = %+v, want %+v", got, want)
	}
}

func TestDictionary_WritesSQLThatEscapesQuotes(t *testing.T) {
	values := dictionary{
		Categories: []string{"Children's Game", "Print & Play"},
		Mechanics:  []string{"Auction/Bidding"},
	}

	got := values.insertStatements()

	want := "insert into game_categories (name) values\n    ('Children''s Game'),\n    ('Print & Play');\n\n" +
		"insert into game_mechanics (name) values\n    ('Auction/Bidding');\n"
	if got != want {
		t.Errorf("statements =\n%s\nwant\n%s", got, want)
	}
}

func TestDictionary_WritesNothingForAnEmptyList(t *testing.T) {
	if got := (dictionary{}).insertStatements(); strings.Contains(got, "insert") {
		t.Errorf("statements = %q, want none: an insert without values is a syntax error", got)
	}
}
