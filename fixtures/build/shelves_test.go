package main

import (
	"slices"
	"strings"
	"testing"
)

func intPointer(value int) *int        { return &value }
func textPointer(value string) *string { return &value }

// shelvesOfTwoUsers: the old ids 10, 20 and 30 are the BGG games 1000, 2000 and 3000. Only 1000 and 3000
// stay in the catalog, as the games 1 and 2, and the new catalog has two more games, 3 and 4.
func shelvesOfTwoUsers() []sampleUser {
	return []sampleUser{
		{ID: 1, Username: "first", Shelf: []shelfEntry{
			{GameID: 10, Section: "owned", Rating: intPointer(9), Notes: textPointer("loved it"), AddedAt: "2026-01-01T10:00:00Z"},
			{GameID: 20, Section: "wishlist", AddedAt: "2026-02-01T10:00:00Z"},
			{GameID: 30, Section: "owned", Rating: intPointer(4), AddedAt: "2026-03-01T10:00:00Z"},
		}},
		{ID: 2, Username: "second", Shelf: []shelfEntry{
			{GameID: 20, Section: "owned", Rating: intPointer(7), AddedAt: "2026-04-01T10:00:00Z"},
		}},
		{ID: 3, Username: "empty"},
	}
}

var (
	oldToBGG = map[int64]int64{10: 1000, 20: 2000, 30: 3000}
	bggToNew = map[int64]int64{1000: 1, 3000: 2, 4000: 3, 5000: 4}
)

func TestRemapShelves_RenumbersTheGamesThatStay(t *testing.T) {
	got, _, err := remapShelves(shelvesOfTwoUsers(), oldToBGG, bggToNew, 7)
	if err != nil {
		t.Fatal(err)
	}

	first := got[0].Shelf
	if first[0].GameID != 1 || first[2].GameID != 2 {
		t.Errorf("games = %d and %d, want 1 and 2 (the new ids of BGG games 1000 and 3000)", first[0].GameID, first[2].GameID)
	}
	if first[0].Section != "owned" || *first[0].Rating != 9 || *first[0].Notes != "loved it" || first[0].AddedAt != "2026-01-01T10:00:00Z" {
		t.Errorf("an item that stays changed: %+v", first[0])
	}
}

func TestRemapShelves_PutsAnotherGameOfTheCatalogInPlaceOfOneThatIsGone(t *testing.T) {
	got, summaries, err := remapShelves(shelvesOfTwoUsers(), oldToBGG, bggToNew, 7)
	if err != nil {
		t.Fatal(err)
	}

	replaced := got[0].Shelf[1]
	if len(got[0].Shelf) != 3 {
		t.Errorf("the shelf has %d items, want 3 (the size is kept)", len(got[0].Shelf))
	}
	if replaced.GameID != 3 && replaced.GameID != 4 {
		t.Errorf("replacement = game %d, want 3 or 4: the games 1 and 2 are on this shelf already", replaced.GameID)
	}
	if summaries[0] != (shelfSummary{Username: "first", Kept: 2, Replaced: 1}) || summaries[1] != (shelfSummary{Username: "second", Replaced: 1}) {
		t.Errorf("summaries = %+v, want 2 kept and 1 replaced for the first user, 1 replaced for the second", summaries)
	}
}

func TestRemapShelves_ReplacementKeepsEverythingButTheGame(t *testing.T) {
	got, _, err := remapShelves(shelvesOfTwoUsers(), oldToBGG, bggToNew, 7)
	if err != nil {
		t.Fatal(err)
	}

	replaced := got[1].Shelf[0]
	if replaced.Section != "owned" || *replaced.Rating != 7 || replaced.AddedAt != "2026-04-01T10:00:00Z" {
		t.Errorf("replaced item = %+v, want the section, the rating and the date of the item it replaces", replaced)
	}
	if replaced.GameID < 1 || replaced.GameID > 4 {
		t.Errorf("game = %d, want one of the games 1..4 of the new catalog", replaced.GameID)
	}
}

func TestRemapShelves_NeverPutsAGameOnAShelfTwice(t *testing.T) {
	// 40 games stay out of 60: every shelf of 30 has to be refilled with games it does not hold yet
	oldIDs, newByBGG := make(map[int64]int64), make(map[int64]int64)
	var shelf []shelfEntry
	for old := int64(1); old <= 30; old++ {
		oldIDs[old] = old + 1000
		if old%3 != 0 { // two of three stay
			newByBGG[old+1000] = old
		}
		shelf = append(shelf, shelfEntry{GameID: old, Section: "owned", AddedAt: "2026-01-01T10:00:00Z"})
	}
	for extra := int64(31); extra <= 40; extra++ {
		newByBGG[extra+1000] = extra
	}

	for seed := uint64(1); seed <= 20; seed++ {
		got, _, err := remapShelves([]sampleUser{{ID: 1, Shelf: slices.Clone(shelf)}}, oldIDs, newByBGG, seed)
		if err != nil {
			t.Fatal(err)
		}
		seen := make(map[int64]bool)
		for _, entry := range got[0].Shelf {
			if seen[entry.GameID] || entry.GameID < 1 || entry.GameID > 40 {
				t.Fatalf("seed %d: game %d is twice on the shelf or not in the catalog", seed, entry.GameID)
			}
			seen[entry.GameID] = true
		}
	}
}

func TestRemapShelves_GivesTheSameAnswerForTheSameSeed(t *testing.T) {
	oldIDs, newByBGG := make(map[int64]int64), make(map[int64]int64)
	var shelf []shelfEntry
	for old := int64(1); old <= 10; old++ {
		oldIDs[old] = old + 1000 // none of them stays: every item is replaced
		shelf = append(shelf, shelfEntry{GameID: old, Section: "owned", AddedAt: "2026-01-01T10:00:00Z"})
	}
	for extra := int64(1); extra <= 500; extra++ {
		newByBGG[extra+5000] = extra
	}
	users := func() []sampleUser { return []sampleUser{{ID: 1, Shelf: slices.Clone(shelf)}} }

	one, _, _ := remapShelves(users(), oldIDs, newByBGG, 42)
	again, _, _ := remapShelves(users(), oldIDs, newByBGG, 42)
	other, _, _ := remapShelves(users(), oldIDs, newByBGG, 43)

	if !slices.Equal(one[0].Shelf, again[0].Shelf) {
		t.Error("the same seed gave two different shelves")
	}
	if slices.Equal(one[0].Shelf, other[0].Shelf) {
		t.Error("another seed gave the same shelf (the seed does nothing)")
	}
}

func TestRemapShelves_RefusesWhatItCannotRemap(t *testing.T) {
	t.Run("an item of a game the old catalog did not have", func(t *testing.T) {
		users := []sampleUser{{Username: "x", Shelf: []shelfEntry{{GameID: 999, Section: "owned"}}}}
		if _, _, err := remapShelves(users, oldToBGG, bggToNew, 1); err == nil {
			t.Error("want an error, got none")
		}
	})
	t.Run("a shelf longer than the catalog", func(t *testing.T) {
		five := []shelfEntry{{GameID: 20}, {GameID: 20}, {GameID: 20}, {GameID: 20}, {GameID: 20}} // the catalog has four games
		users := []sampleUser{{Username: "x", Shelf: five}}
		if _, _, err := remapShelves(users, oldToBGG, bggToNew, 1); err == nil {
			t.Error("want an error, got none")
		}
	})
}

func TestMapPreviousIDs_FindsTheBGGGameOfEveryOldGame(t *testing.T) {
	ranking := []rankedGame{
		{BGGID: 11, Name: "Unique", YearPublished: 2000, UsersRated: 50},
		{BGGID: 21, Name: "Twin", YearPublished: 2001, UsersRated: 70},
		{BGGID: 22, Name: "Twin", YearPublished: 2001, UsersRated: 90},
		{BGGID: 31, Name: "Twin", YearPublished: 1999, UsersRated: 70},
	}
	previous := []previousGame{
		{ID: 1, Name: "Unique", YearPublished: 2000, UsersRated: 50},
		{ID: 2, Name: "Twin", YearPublished: 2001, UsersRated: 90},
	}

	got, err := mapPreviousIDs(previous, ranking)
	if err != nil {
		t.Fatal(err)
	}

	if got[1] != 11 || got[2] != 22 {
		t.Errorf("mapping = %v, want old game 1 = BGG 11 and old game 2 = BGG 22 (year and number of ratings tell the twins apart)", got)
	}
}

func TestMapPreviousIDs_RefusesAGameItCannotFindOrTellApart(t *testing.T) {
	ranking := []rankedGame{
		{BGGID: 21, Name: "Twin", YearPublished: 2001, UsersRated: 70},
		{BGGID: 22, Name: "Twin", YearPublished: 2001, UsersRated: 70},
	}
	for name, previous := range map[string]previousGame{
		"unknown":   {ID: 1, Name: "Nowhere", YearPublished: 2000, UsersRated: 5},
		"ambiguous": {ID: 2, Name: "Twin", YearPublished: 2001, UsersRated: 70},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := mapPreviousIDs([]previousGame{previous}, ranking); err == nil {
				t.Error("want an error, got none")
			}
		})
	}
}

func TestUsersFile_IsWrittenAsItWasRead(t *testing.T) {
	input := `{
  "users": [
    {
      "id": 1,
      "username": "ünï.cøde",
      "display_name": "Zoë <3 & Co",
      "bio": "",
      "country": "Poland",
      "joined_at": "2022-02-13T11:32:05Z",
      "is_active": false,
      "shelf": [
        {
          "game_id": 5,
          "section": "owned",
          "rating": 7,
          "notes": "a & b",
          "added_at": "2026-06-14T11:32:05Z"
        },
        {
          "game_id": 6,
          "section": "wishlist",
          "added_at": "2026-06-14T11:32:05Z"
        }
      ]
    },
    {
      "id": 2,
      "username": "bare",
      "display_name": "Bare",
      "bio": "b",
      "country": "",
      "joined_at": "2022-02-13T11:32:05Z",
      "is_active": true,
      "shelf": []
    }
  ]
}
`
	users, err := readUsers(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}

	var output strings.Builder
	if err := writeUsers(&output, users); err != nil {
		t.Fatal(err)
	}

	if output.String() != input {
		t.Errorf("the file changed:\n%s\nwant\n%s", output.String(), input)
	}
}
