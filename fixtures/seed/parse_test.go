package main

import (
	"reflect"
	"strings"
	"testing"
)

func ptr[T any](v T) *T { return &v }

func TestParseGames_MapsAllFields(t *testing.T) {
	const input = `{
	  "metadata": {"total": 1},
	  "games": [{
	    "id": 1,
	    "type": "boardgame",
	    "name": "Brass: Birmingham",
	    "description": "Economy game",
	    "yearpublished": 2018,
	    "minplayers": 2,
	    "maxplayers": 4,
	    "playingtime": 120,
	    "minplaytime": 90,
	    "maxplaytime": 150,
	    "minage": 14,
	    "mechanics": ["Hand Management", "Network Building"],
	    "categories": ["Economic"],
	    "expansions": ["Brass: Lancashire"],
	    "stats": {"usersrated": 60322, "average": 8.5, "bayesaverage": 8.3, "stddev": 1.03, "median": 8.4, "owned": 118743},
	    "subranks": [{"name": "strategygames_rank", "value": 1}]
	  }]
	}`

	got, err := parseGames(strings.NewReader(input))
	if err != nil {
		t.Fatalf("parseGames() error = %v", err)
	}

	want := []game{{
		ID:            1,
		Type:          "boardgame",
		Name:          "Brass: Birmingham",
		Description:   "Economy game",
		YearPublished: ptr(int32(2018)),
		MinPlayers:    ptr(int32(2)),
		MaxPlayers:    ptr(int32(4)),
		PlayingTime:   ptr(int32(120)),
		MinPlayTime:   ptr(int32(90)),
		MaxPlayTime:   ptr(int32(150)),
		MinAge:        ptr(int32(14)),
		Mechanics:     []string{"Hand Management", "Network Building"},
		Categories:    []string{"Economic"},
		Expansions:    []string{"Brass: Lancashire"},
		UsersRated:    60322,
		Average:       8.5,
		BayesAverage:  8.3,
		StdDev:        1.03,
		Median:        8.4,
		Owned:         118743,
		Subranks:      `[{"name":"strategygames_rank","value":1}]`,
	}}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseGames() =\n%+v\nwant\n%+v", got, want)
	}
}

func TestParseGames_MissingValuesBecomeNullsAndEmptyCollections(t *testing.T) {
	const input = `{"games": [
	  {"id": 7, "type": "boardgame", "name": "Sparse", "yearpublished": 0, "minplayers": 0},
	  {"id": 8, "type": "boardgame", "name": "Partial", "minplayers": 2}
	]}`

	got, err := parseGames(strings.NewReader(input))
	if err != nil {
		t.Fatalf("parseGames() error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len(games) = %d, want 2", len(got))
	}

	sparse := got[0]
	for name, v := range map[string]*int32{
		"YearPublished": sparse.YearPublished, "MinPlayers": sparse.MinPlayers, "MaxPlayers": sparse.MaxPlayers,
		"PlayingTime": sparse.PlayingTime, "MinPlayTime": sparse.MinPlayTime, "MaxPlayTime": sparse.MaxPlayTime,
		"MinAge": sparse.MinAge,
	} {
		if v != nil {
			t.Errorf("%s = %d, want nil (NULL) for missing or zero value", name, *v)
		}
	}

	for name, v := range map[string][]string{
		"Mechanics": sparse.Mechanics, "Categories": sparse.Categories, "Expansions": sparse.Expansions,
	} {
		if v == nil || len(v) != 0 {
			t.Errorf("%s = %#v, want an empty non-nil slice", name, v)
		}
	}
	if sparse.Subranks != "[]" {
		t.Errorf("Subranks = %q, want %q", sparse.Subranks, "[]")
	}

	if p := got[1].MinPlayers; p == nil || *p != 2 {
		t.Errorf("MinPlayers = %v, want 2", p)
	}
	if got[1].MaxPlayers != nil {
		t.Errorf("MaxPlayers = %v, want nil", *got[1].MaxPlayers)
	}
}

func TestParseGames_RejectsUnusableInput(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{name: "malformed json", input: `{"games": [`},
		{name: "not an object", input: `[1, 2, 3]`},
		{name: "no games key", input: `{"metadata": {"total": 0}}`},
		{name: "empty games list", input: `{"games": []}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := parseGames(strings.NewReader(tt.input)); err == nil {
				t.Errorf("parseGames() = %d games, want an error", len(got))
			}
		})
	}
}
