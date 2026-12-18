package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func brassBirmingham() selectedGame {
	return selectedGame{
		rankedGame: rankedGame{
			BGGID: 224517, Name: "Brass: Birmingham", YearPublished: 2018, Rank: 1,
			BayesAverage: 8.3899, Average: 8.55928, UsersRated: 60322,
			Subranks: []subrank{{Name: "strategygames_rank", Value: 1}},
		},
		Details: gameDetails{
			MinPlayers: 2, MaxPlayers: 4, PlayingTime: 120, MinPlayTime: 60, MaxPlayTime: 120, MinAge: 14,
			Categories: []string{"Economic", "Industry / Manufacturing"},
			Mechanics:  []string{"Hand Management", "Income", "Loans", "Network and Route Building"},
			Expansions: []string{"Brass: Birmingham – Promo"}, Owned: 118743,
		},
	}
}

func TestBuildGames_NumbersTheGamesInTheOrderOfTheRankingAndCarriesTheirData(t *testing.T) {
	second := brassBirmingham()
	second.Name = "Second Game"

	got := buildGames([]selectedGame{brassBirmingham(), second})

	if got[0].ID != 1 || got[1].ID != 2 {
		t.Errorf("ids = %d, %d, want 1, 2 (the place in the ranking)", got[0].ID, got[1].ID)
	}
	first := got[0]
	want := fixtureGame{
		ID: 1, Type: "boardgame", Name: "Brass: Birmingham", Description: first.Description,
		YearPublished: 2018, MinPlayers: 2, MaxPlayers: 4, PlayingTime: 120, MinPlayTime: 60, MaxPlayTime: 120, MinAge: 14,
		Mechanics:  []string{"Hand Management", "Income", "Loans", "Network and Route Building"},
		Categories: []string{"Economic", "Industry / Manufacturing"},
		Expansions: []string{"Brass: Birmingham – Promo"},
		Stats:      fixtureStats{UsersRated: 60322, Average: 8.55928, BayesAverage: 8.3899, Owned: 118743},
		Subranks:   []subrank{{Name: "strategygames_rank", Value: 1}},
	}
	if !reflect.DeepEqual(first, want) {
		t.Errorf("game = %+v\nwant   %+v", first, want)
	}
}

func TestBuildGames_NeverLeavesAListOrAnArrayEmptyInTheJSON(t *testing.T) {
	bare := selectedGame{rankedGame: rankedGame{BGGID: 1, Name: "Bare", Rank: 1}}

	encoded, err := json.Marshal(buildGames([]selectedGame{bare})[0])
	if err != nil {
		t.Fatal(err)
	}

	for _, field := range []string{`"mechanics":[]`, `"categories":[]`, `"expansions":[]`, `"subranks":[]`} {
		if !strings.Contains(string(encoded), field) {
			t.Errorf("%s is missing from %s", field, encoded)
		}
	}
}

func TestDescribeGame(t *testing.T) {
	testCases := []struct {
		name string
		game selectedGame
		want string
	}{
		{
			"everything is known", brassBirmingham(),
			"Brass: Birmingham is a board game from 2018 featuring hand management, income and loans. Ideal for 2-4 players, playing time approx. 60-120 minutes.",
		},
		{
			"no mechanics: the categories describe it",
			selectedGame{rankedGame: rankedGame{Name: "Quiz", YearPublished: 1999}, Details: gameDetails{Categories: []string{"Trivia", "Party Game"}, MinPlayers: 2, MaxPlayers: 2, PlayingTime: 30}},
			"Quiz is a board game from 1999 featuring trivia and party game. Ideal for 2 players, playing time approx. 30 minutes.",
		},
		{
			"one feature", selectedGame{rankedGame: rankedGame{Name: "Duel", YearPublished: 2010}, Details: gameDetails{MinPlayers: 2, MaxPlayers: 2, Mechanics: []string{"Dice Rolling"}}},
			"Duel is a board game from 2010 featuring dice rolling. Ideal for 2 players.",
		},
		{
			"nothing is known", selectedGame{rankedGame: rankedGame{Name: "Mystery"}},
			"Mystery is a board game.",
		},
		{
			"only the year", selectedGame{rankedGame: rankedGame{Name: "Old", YearPublished: -2200}},
			"Old is a board game from -2200.",
		},
		{
			"features without a year", selectedGame{rankedGame: rankedGame{Name: "Timeless"}, Details: gameDetails{Mechanics: []string{"Flicking", "Team-Based Game"}}},
			"Timeless is a board game featuring flicking and team-based game.",
		},
		{
			"time known and players not",
			selectedGame{rankedGame: rankedGame{Name: "Solo Time", YearPublished: 2010}, Details: gameDetails{PlayingTime: 45}},
			"Solo Time is a board game from 2010. Playing time approx. 45 minutes.",
		},
		{
			"one player is not plural",
			selectedGame{rankedGame: rankedGame{Name: "Solitaire"}, Details: gameDetails{MinPlayers: 1, MaxPlayers: 1}},
			"Solitaire is a board game. Ideal for 1 player.",
		},
		{
			"more than three mechanics: the first three",
			selectedGame{rankedGame: rankedGame{Name: "Busy"}, Details: gameDetails{Mechanics: []string{"A", "B", "C", "D"}}},
			"Busy is a board game featuring a, b and c.",
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := describeGame(testCase.game); got != testCase.want {
				t.Errorf("describeGame = %q\nwant         %q", got, testCase.want)
			}
		})
	}
}

func TestBuildGames_ListsEachExpansionOnce(t *testing.T) {
	game := selectedGame{rankedGame: rankedGame{BGGID: 1, Name: "Many", Rank: 1},
		Details: gameDetails{Expansions: []string{"First", "Second", "First", "Third", "Second"}}}

	got := buildGames([]selectedGame{game})[0].Expansions

	if want := []string{"First", "Second", "Third"}; !reflect.DeepEqual(got, want) {
		t.Errorf("expansions = %q, want %q (the first occurrence of each, in the order of the dataset)", got, want)
	}
}
