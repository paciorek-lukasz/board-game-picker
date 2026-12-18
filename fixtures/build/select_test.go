package main

import (
	"slices"
	"testing"
)

func rankedBaseGame(bggID int64, name string, rank int) rankedGame {
	return rankedGame{BGGID: bggID, Name: name, Rank: rank, YearPublished: 2000, UsersRated: 100}
}

func namesOf(games []selectedGame) []string {
	names := make([]string, 0, len(games))
	for _, game := range games {
		names = append(names, game.Name)
	}
	return names
}

func detailsForAll(ids ...int64) map[int64]gameDetails {
	details := make(map[int64]gameDetails, len(ids))
	for _, id := range ids {
		details[id] = gameDetails{MinPlayers: 2}
	}
	return details
}

func TestSelectGames_TakesTheBestRankedGamesThatHaveAttributes(t *testing.T) {
	ranking := []rankedGame{
		rankedBaseGame(3, "Third", 3), rankedBaseGame(1, "First", 1), rankedBaseGame(2, "Second", 2), rankedBaseGame(4, "Fourth", 4),
	}

	got, err := selectGames(ranking, detailsForAll(1, 2, 3, 4), 3)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"First", "Second", "Third"}; !slices.Equal(namesOf(got), want) {
		t.Errorf("selected = %v, want %v (in the order of the ranking, not of the file)", namesOf(got), want)
	}
}

func TestSelectGames_SkipsWhatTheCatalogDoesNotHold(t *testing.T) {
	expansion := rankedBaseGame(2, "An Expansion", 2)
	expansion.IsExpansion = true
	ranking := []rankedGame{
		rankedBaseGame(1, "First", 1), expansion, rankedBaseGame(3, "Not Ranked", 0),
		rankedBaseGame(4, "No Attributes", 4), rankedBaseGame(5, "Fifth", 5),
	}

	got, err := selectGames(ranking, detailsForAll(1, 2, 3, 5), 10)
	if err == nil {
		t.Fatalf("selected %v, want an error that there are fewer than 10 games", namesOf(got))
	}

	got, err = selectGames(ranking, detailsForAll(1, 2, 3, 5), 2)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"First", "Fifth"}; !slices.Equal(namesOf(got), want) {
		t.Errorf("selected = %v, want %v (no expansion, no unranked game, none without attributes)", namesOf(got), want)
	}
}

func TestSelectGames_KeepsOnlyTheFirstGameOfAName(t *testing.T) {
	ranking := []rankedGame{
		rankedBaseGame(1, "Twin", 1), rankedBaseGame(2, "Other", 2), rankedBaseGame(3, "Twin", 3), rankedBaseGame(4, "Last", 4),
	}

	got, err := selectGames(ranking, detailsForAll(1, 2, 3, 4), 3)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"Twin", "Other", "Last"}; !slices.Equal(namesOf(got), want) {
		t.Errorf("selected = %v, want %v", namesOf(got), want)
	}
	if got[0].BGGID != 1 {
		t.Errorf("the game kept is %d, want the better ranked one, 1", got[0].BGGID)
	}
}

func TestSelectGames_ASecondGameOfANameIsNotPromotedWhenTheFirstHasNoAttributes(t *testing.T) {
	ranking := []rankedGame{rankedBaseGame(1, "Twin", 1), rankedBaseGame(2, "Twin", 2), rankedBaseGame(3, "Other", 3)}

	got, err := selectGames(ranking, detailsForAll(2, 3), 2)
	if err == nil {
		t.Fatalf("selected %v, want an error: the name belongs to the first game, which has no attributes", namesOf(got))
	}
}

func TestSelectGames_CarriesTheAttributesOfTheGame(t *testing.T) {
	details := map[int64]gameDetails{7: {MinPlayers: 3, Categories: []string{"Economic"}}}

	got, err := selectGames([]rankedGame{rankedBaseGame(7, "Seventh", 1)}, details, 1)
	if err != nil {
		t.Fatal(err)
	}

	if got[0].Details.MinPlayers != 3 || !slices.Equal(got[0].Details.Categories, []string{"Economic"}) {
		t.Errorf("selected = %+v, want the attributes of game 7", got[0])
	}
}
