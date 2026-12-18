package main

import (
	"reflect"
	"strings"
	"testing"
)

const rankingHeader = "id,name,yearpublished,rank,bayesaverage,average,usersrated,is_expansion,abstracts_rank,cgs_rank,childrensgames_rank,familygames_rank,partygames_rank,strategygames_rank,thematic_rank,wargames_rank\n"

func TestReadRanking_ReadsAGameWithItsRatingsAndSubranks(t *testing.T) {
	input := rankingHeader +
		`224517,"Brass: Birmingham",2018,1,8.3899,8.55928,60322,0,,,,,,1,,` + "\n" +
		`30,Gloomhaven,2017,4,8.28959,8.53165,67776,0,,,,,,5,2,` + "\n"

	got, err := readRanking(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}

	want := []rankedGame{
		{BGGID: 224517, Name: "Brass: Birmingham", YearPublished: 2018, Rank: 1, BayesAverage: 8.3899, Average: 8.55928, UsersRated: 60322,
			Subranks: []subrank{{Name: "strategygames_rank", Value: 1}}},
		{BGGID: 30, Name: "Gloomhaven", YearPublished: 2017, Rank: 4, BayesAverage: 8.28959, Average: 8.53165, UsersRated: 67776,
			Subranks: []subrank{{Name: "strategygames_rank", Value: 5}, {Name: "thematic_rank", Value: 2}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ranking = %+v, want %+v", got, want)
	}
}

func TestReadRanking_MarksExpansionsAndUnrankedGames(t *testing.T) {
	input := rankingHeader +
		`1,"Some Expansion",2015,120,6.1,6.5,300,1,,,,,,,,` + "\n" +
		`2,"Never Ranked",2020,0,0,0,10,0,,,,,,,,` + "\n" +
		`3,"No Year",,50,7,7,500,0,,,,,,,,` + "\n"

	got, err := readRanking(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}

	if !got[0].IsExpansion || got[1].Rank != 0 || got[2].YearPublished != 0 {
		t.Errorf("ranking = %+v, want an expansion, an unranked game (rank 0) and a game without a year (0)", got)
	}
}

func TestReadRanking_RejectsAFileThatIsNotTheRanking(t *testing.T) {
	for name, input := range map[string]string{
		"empty":                "",
		"a missing column":     "id,name\n1,Game\n",
		"a game without an id": rankingHeader + `,"Game",2018,1,8,8,100,0,,,,,,,,` + "\n",
		"a bad number":         rankingHeader + `x,"Game",2018,1,8,8,100,0,,,,,,,,` + "\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := readRanking(strings.NewReader(input)); err == nil {
				t.Error("want an error, got none")
			}
		})
	}
}
