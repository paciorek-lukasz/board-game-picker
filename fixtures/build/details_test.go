package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseTextList_ReadsPythonStyleLists(t *testing.T) {
	testCases := []struct {
		name  string
		input string
		want  []string
	}{
		{"empty text", "", nil},
		{"empty list", "[]", nil},
		{"NA is how the dataset says there is nothing", "NA", nil},
		{"one value", "['Economic']", []string{"Economic"}},
		{"several values", "['Card Game', 'Fantasy', 'Party Game']", []string{"Card Game", "Fantasy", "Party Game"}},
		{"a value with an apostrophe is in double quotes", `['Card Game', "Children's Game", 'Educational']`, []string{"Card Game", "Children's Game", "Educational"}},
		{"a comma inside a value", "['Auction/Bidding', 'Pandemic: Promo, Part 2']", []string{"Auction/Bidding", "Pandemic: Promo, Part 2"}},
		{"an escaped quote", `['It\'s here']`, []string{"It's here"}},
		{"spaces around", "[ 'A' ,  'B' ]", []string{"A", "B"}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := parseTextList(testCase.input)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, testCase.want) {
				t.Errorf("parseTextList(%q) = %q, want %q", testCase.input, got, testCase.want)
			}
		})
	}
}

func TestParseTextList_RejectsWhatIsNotAList(t *testing.T) {
	for _, input := range []string{"Economic", "['Economic'", "['Economic' 'Fantasy']", "['unterminated]", "[1, 2]"} {
		t.Run(input, func(t *testing.T) {
			if _, err := parseTextList(input); err == nil {
				t.Errorf("parseTextList(%q): want an error, got none", input)
			}
		})
	}
}

const detailsHeader = "num,id,primary,description,yearpublished,minplayers,maxplayers,playingtime,minplaytime,maxplaytime,minage,boardgamecategory,boardgamemechanic,boardgamefamily,boardgameexpansion,boardgameimplementation,boardgamedesigner,boardgameartist,boardgamepublisher,owned,trading,wanting,wishing\n"

func TestReadDetails_ReadsTheAttributesOfAGame(t *testing.T) {
	input := detailsHeader +
		`0,30549,Pandemic,"A long description, with a comma",2008,2,4,45,45,45,8,"['Medical']","['Cooperative Game', 'Hand Management']",[],"['Pandemic: In the Lab', ""Pandemic: Reign of Cthulhu""]",[],[],[],[],168364,1,2,3` + "\n"

	got, err := readDetails(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}

	want := map[int64]gameDetails{30549: {
		MinPlayers: 2, MaxPlayers: 4, PlayingTime: 45, MinPlayTime: 45, MaxPlayTime: 45, MinAge: 8,
		Categories: []string{"Medical"}, Mechanics: []string{"Cooperative Game", "Hand Management"},
		Expansions: []string{"Pandemic: In the Lab", "Pandemic: Reign of Cthulhu"}, Owned: 168364,
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("details = %+v, want %+v", got, want)
	}
}

func TestReadDetails_RejectsAFileThatIsNotTheDetails(t *testing.T) {
	for name, input := range map[string]string{
		"empty":                "",
		"a missing column":     "id,primary\n1,Game\n",
		"a bad list":           detailsHeader + `0,1,Game,d,2000,2,4,45,45,45,8,not a list,"[]",[],"[]",[],[],[],[],10,0,0,0` + "\n",
		"a game without an id": detailsHeader + `0,,Game,d,2000,2,4,45,45,45,8,"[]","[]",[],"[]",[],[],[],[],10,0,0,0` + "\n",
		"a bad number":         detailsHeader + `0,1,Game,d,2000,x,4,45,45,45,8,"[]","[]",[],"[]",[],[],[],[],10,0,0,0` + "\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := readDetails(strings.NewReader(input)); err == nil {
				t.Error("want an error, got none")
			}
		})
	}
}
