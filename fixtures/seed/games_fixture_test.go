package main

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// These tests check the sample games themselves, which are made by fixtures/build and loaded by
// `make seed`: they must pass the parser, be numbered by the ranking, use only the values the
// catalog allows, and give the demo accounts the shelves they are there for (ADR 0003).

func loadSampleGames(t *testing.T) []game {
	t.Helper()
	file, err := os.Open("../games_fixture.json")
	if err != nil {
		t.Fatalf("open games fixture: %v", err)
	}
	defer file.Close()

	games, err := parseGames(file)
	if err != nil {
		t.Fatalf("games fixture does not parse: %v", err)
	}
	return games
}

func TestGamesFixture_IsNumberedByTheRankingWithoutGapsOrRepeatedNames(t *testing.T) {
	games := loadSampleGames(t)

	names := make(map[string]int64, len(games))
	for position, sampleGame := range games {
		if want := int64(position + 1); sampleGame.ID != want {
			t.Fatalf("game number %d has id %d, want %d: the ids are the places in the ranking, from 1, without gaps", position+1, sampleGame.ID, want)
		}
		if first, repeated := names[sampleGame.Name]; repeated {
			t.Errorf("%q is the name of the games %d and %d", sampleGame.Name, first, sampleGame.ID)
		}
		names[sampleGame.Name] = sampleGame.ID
		if sampleGame.Type != "boardgame" {
			t.Errorf("game %d %q is a %q, want a boardgame: the catalog holds no expansions", sampleGame.ID, sampleGame.Name, sampleGame.Type)
		}
	}
}

func TestGamesFixture_IsOrderedByTheRatingOfTheRanking(t *testing.T) {
	games := loadSampleGames(t)

	for position := 1; position < len(games); position++ {
		if games[position].BayesAverage > games[position-1].BayesAverage {
			t.Errorf("game %d %q is rated %.5f, higher than game %d before it (%.5f)",
				games[position].ID, games[position].Name, games[position].BayesAverage, games[position-1].ID, games[position-1].BayesAverage)
		}
	}
}

func TestGamesFixture_UsesOnlyValuesOfTheDictionariesOfTheCatalog(t *testing.T) {
	categories, mechanics := dictionariesAfterTheMigrations(t)

	if err := checkGameAttributes(loadSampleGames(t), categories, mechanics); err != nil {
		t.Error(err)
	}
}

func TestGamesFixture_DescribesWhatIsKnownAboutEveryGame(t *testing.T) {
	for _, sampleGame := range loadSampleGames(t) {
		if !strings.HasPrefix(sampleGame.Description, sampleGame.Name+" is a ") {
			t.Errorf("game %d %q has the description %q", sampleGame.ID, sampleGame.Name, sampleGame.Description)
		}
		if sampleGame.UsersRated <= 0 || sampleGame.BayesAverage <= 0 {
			t.Errorf("game %d %q has no ratings, so it could not be ranked", sampleGame.ID, sampleGame.Name)
		}
	}
}

func TestUsersFixture_DemoAccountsKeepTheShelvesTheyAreThereFor(t *testing.T) {
	likedGames := func(sampleUser user) (owned, anySection int) {
		for _, item := range sampleUser.Shelf {
			if item.Rating != nil && *item.Rating >= 7 {
				anySection++
				if item.Section == "owned" {
					owned++
				}
			}
		}
		return owned, anySection
	}
	accounts := make(map[string]user)
	for _, sampleUser := range loadSampleUsers(t) {
		accounts[sampleUser.Username] = sampleUser
	}

	collector, ok := accounts["demo.collector"]
	if !ok {
		t.Fatal("the account demo.collector is missing")
	}
	if owned, _ := likedGames(collector); owned < 15 {
		t.Errorf("demo.collector owns %d games rated 7 or more, want at least 15 for every recommendation to work", owned)
	}

	if newbie, ok := accounts["demo.newbie"]; !ok || len(newbie.Shelf) != 0 {
		t.Errorf("demo.newbie must exist with an empty shelf, got %d items (exists: %v)", len(newbie.Shelf), ok)
	}

	casual, ok := accounts["demo.casual"]
	if !ok {
		t.Fatal("the account demo.casual is missing")
	}
	if _, liked := likedGames(casual); liked != 2 {
		t.Errorf("demo.casual likes %d games, want exactly 2: one more and recommendations by ratings would work, one fewer would not show the refusal", liked)
	}
}

// dictionariesAfterTheMigrations replays what the migrations of the catalog do to the two
// dictionary tables: every migration may empty them and insert values.
func dictionariesAfterTheMigrations(t *testing.T) (categories, mechanics []string) {
	t.Helper()
	files, err := filepath.Glob("../../services/catalog/migrations/*.up.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("no migrations of the catalog found: %v", err)
	}
	sort.Strings(files)

	statement := regexp.MustCompile(`(?s)(delete from game_(categories|mechanics)\s*;)|(insert into game_(categories|mechanics) \(name\) values(.*?);)`)
	value := regexp.MustCompile(`\('((?:[^']|'')*)'\)`)
	tables := map[string]map[string]bool{"categories": {}, "mechanics": {}}
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, found := range statement.FindAllStringSubmatch(string(content), -1) {
			if found[1] != "" {
				tables[found[2]] = map[string]bool{}
				continue
			}
			for _, row := range value.FindAllStringSubmatch(found[5], -1) {
				tables[found[4]][strings.ReplaceAll(row[1], "''", "'")] = true
			}
		}
	}
	for name := range tables["categories"] {
		categories = append(categories, name)
	}
	for name := range tables["mechanics"] {
		mechanics = append(mechanics, name)
	}
	if len(categories) == 0 || len(mechanics) == 0 {
		t.Fatalf("the migrations leave %d categories and %d mechanics in the dictionaries", len(categories), len(mechanics))
	}
	return categories, mechanics
}
