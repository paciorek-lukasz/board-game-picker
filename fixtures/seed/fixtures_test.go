package main

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

// These tests check the data files themselves, which are loaded by `make seed`: the sample
// users must obey the rules of the users service, point at games that exist in the sample
// catalog, and keep the edge cases that the sample data is there to show.

var validUsernamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{3,32}$`)

func loadSampleUsers(t *testing.T) []user {
	t.Helper()
	file, err := os.Open("../users_fixture.json")
	if err != nil {
		t.Fatalf("open users fixture: %v", err)
	}
	defer file.Close()

	users, err := parseUsers(file)
	if err != nil {
		t.Fatalf("users fixture does not parse: %v", err)
	}
	return users
}

func TestUsersFixture_UsernamesFollowTheRulesOfTheUsersService(t *testing.T) {
	for _, sampleUser := range loadSampleUsers(t) {
		if !validUsernamePattern.MatchString(sampleUser.Username) {
			t.Errorf("user %d: username %q breaks the rules (3-32 ASCII letters, digits, '_', '.', '-')", sampleUser.ID, sampleUser.Username)
		}
	}
}

func TestUsersFixture_ShelvesPointAtGamesOfTheSampleCatalog(t *testing.T) {
	gamesFile, err := os.Open("../games_fixture.json")
	if err != nil {
		t.Fatalf("open games fixture: %v", err)
	}
	defer gamesFile.Close()
	var games struct {
		Games []struct {
			ID int64 `json:"id"`
		} `json:"games"`
	}
	if err := json.NewDecoder(gamesFile).Decode(&games); err != nil {
		t.Fatalf("decode games fixture: %v", err)
	}
	knownGames := make(map[int64]bool, len(games.Games))
	for _, game := range games.Games {
		knownGames[game.ID] = true
	}

	for _, sampleUser := range loadSampleUsers(t) {
		for _, item := range sampleUser.Shelf {
			if !knownGames[item.GameID] {
				t.Errorf("user %d (%s): game %d is not in games_fixture.json, so AddToShelf would reject it", sampleUser.ID, sampleUser.Username, item.GameID)
			}
		}
	}
}

func TestUsersFixture_KeepsTheEdgeCasesItIsThereToShow(t *testing.T) {
	var (
		hasArchivedUser, hasArchivedUserWithShelf, hasUserWithoutShelf       bool
		hasBothSections, hasItemWithoutRatingAndNotes, hasNotesWithLineBreak bool
		hasNonASCIIDisplayName, hasMultiLineBio, hasUserWithoutBioAndCountry bool
		hasShelfLongerThanTheDefaultPage, hasMixedCaseUsername               bool
	)
	sections := map[string]bool{}

	for _, sampleUser := range loadSampleUsers(t) {
		hasArchivedUser = hasArchivedUser || !sampleUser.IsActive
		hasArchivedUserWithShelf = hasArchivedUserWithShelf || (!sampleUser.IsActive && len(sampleUser.Shelf) > 0)
		hasUserWithoutShelf = hasUserWithoutShelf || len(sampleUser.Shelf) == 0
		hasShelfLongerThanTheDefaultPage = hasShelfLongerThanTheDefaultPage || len(sampleUser.Shelf) > 50
		hasNonASCIIDisplayName = hasNonASCIIDisplayName || utf8.RuneCountInString(sampleUser.DisplayName) != len(sampleUser.DisplayName)
		hasMultiLineBio = hasMultiLineBio || containsLineBreak(sampleUser.Bio)
		hasUserWithoutBioAndCountry = hasUserWithoutBioAndCountry || (sampleUser.Bio == "" && sampleUser.Country == "")
		hasMixedCaseUsername = hasMixedCaseUsername || (sampleUser.Username != strings.ToLower(sampleUser.Username))

		for _, item := range sampleUser.Shelf {
			sections[item.Section] = true
			hasItemWithoutRatingAndNotes = hasItemWithoutRatingAndNotes || (item.Rating == nil && item.Notes == nil)
			hasNotesWithLineBreak = hasNotesWithLineBreak || (item.Notes != nil && containsLineBreak(*item.Notes))
		}
	}
	hasBothSections = sections["owned"] && sections["wishlist"]

	for description, present := range map[string]bool{
		"an archived user":                                   hasArchivedUser,
		"an archived user that still has a shelf":            hasArchivedUserWithShelf,
		"a user without any shelf item":                      hasUserWithoutShelf,
		"a shelf longer than the default page of 50":         hasShelfLongerThanTheDefaultPage,
		"items in both sections":                             hasBothSections,
		"an item without rating and notes":                   hasItemWithoutRatingAndNotes,
		"notes with a line break":                            hasNotesWithLineBreak,
		"a display name with letters outside ASCII":          hasNonASCIIDisplayName,
		"a bio with several lines":                           hasMultiLineBio,
		"a user without bio and country":                     hasUserWithoutBioAndCountry,
		"a username with capital letters (case-insensitive)": hasMixedCaseUsername,
	} {
		if !present {
			t.Errorf("the users fixture has lost an edge case: %s", description)
		}
	}
}

func containsLineBreak(text string) bool { return strings.Contains(text, "\n") }
