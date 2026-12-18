package main

import (
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"slices"
)

// usersFile is the users fixture, as `make seed` loads it. Only the shelf is changed here; the
// other fields are read and written back as they are.
type usersFile struct {
	Users []sampleUser `json:"users"`
}

type sampleUser struct {
	ID          int64        `json:"id"`
	Username    string       `json:"username"`
	DisplayName string       `json:"display_name"`
	Bio         string       `json:"bio"`
	Country     string       `json:"country"`
	JoinedAt    string       `json:"joined_at"`
	IsActive    bool         `json:"is_active"`
	Shelf       []shelfEntry `json:"shelf"`
}

type shelfEntry struct {
	GameID  int64   `json:"game_id"`
	Section string  `json:"section"`
	Rating  *int    `json:"rating,omitempty"`
	Notes   *string `json:"notes,omitempty"`
	AddedAt string  `json:"added_at"`
}

func readUsers(source io.Reader) ([]sampleUser, error) {
	decoder := json.NewDecoder(source)
	decoder.DisallowUnknownFields() // a field this tool does not know would be lost when the file is written
	var file usersFile
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("read the users fixture: %w", err)
	}
	return file.Users, nil
}

// writeUsers writes the file the way the fixtures are written: two spaces of indent, no escaping of &, < and >.
func writeUsers(destination io.Writer, users []sampleUser) error {
	file := usersFile{Users: make([]sampleUser, 0, len(users))}
	for _, user := range users {
		if user.Shelf == nil {
			user.Shelf = []shelfEntry{}
		}
		file.Users = append(file.Users, user)
	}
	return writeIndentedJSON(destination, file)
}

func writeIndentedJSON(destination io.Writer, value any) error {
	encoder := json.NewEncoder(destination)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

// previousGame is a game of the earlier fixture, whose ids the shelves still use.
type previousGame struct {
	ID            int64
	Name          string
	YearPublished int
	UsersRated    int64
}

// mapPreviousIDs finds the game at BoardGameGeek behind each game of the earlier fixture. The name
// finds it; when several games have the name, the year and the number of ratings tell them apart.
func mapPreviousIDs(previous []previousGame, ranking []rankedGame) (map[int64]int64, error) {
	byName := make(map[string][]rankedGame)
	for _, game := range ranking {
		byName[game.Name] = append(byName[game.Name], game)
	}

	mapping := make(map[int64]int64, len(previous))
	for _, old := range previous {
		candidates := byName[old.Name]
		if len(candidates) > 1 {
			candidates = slices.DeleteFunc(slices.Clone(candidates), func(candidate rankedGame) bool {
				return candidate.YearPublished != old.YearPublished || candidate.UsersRated != old.UsersRated
			})
		}
		if len(candidates) != 1 {
			return nil, fmt.Errorf("game %d %q (%d, %d ratings): %d games of the ranking fit, want exactly 1",
				old.ID, old.Name, old.YearPublished, old.UsersRated, len(candidates))
		}
		mapping[old.ID] = candidates[0].BGGID
	}
	return mapping, nil
}

// shelfSummary says how many items of a shelf stayed and how many had to be replaced.
type shelfSummary struct {
	Username string
	Kept     int
	Replaced int
}

// remapShelves moves the shelves to the new catalog, whose games are numbered 1..N. An item of a game
// that is in the new catalog gets the new id of the game. An item of a game that is not gets another game
// of the new catalog, chosen at random (the same seed gives the same choice), one that is not on the
// shelf yet, and keeps its section, rating, notes and date. So every shelf keeps its size, and what the
// demo accounts need (how many games are rated high) stays true.
func remapShelves(users []sampleUser, previousToBGG, bggToNew map[int64]int64, seed uint64) ([]sampleUser, []shelfSummary, error) {
	catalogSize := len(bggToNew)
	random := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))

	remapped := make([]sampleUser, 0, len(users))
	summaries := make([]shelfSummary, 0, len(users))
	for _, user := range users {
		if len(user.Shelf) > catalogSize {
			return nil, nil, fmt.Errorf("user %q has %d items on the shelf, more than the %d games of the catalog", user.Username, len(user.Shelf), catalogSize)
		}
		shelf := slices.Clone(user.Shelf)
		onShelf := make(map[int64]bool, len(shelf))
		var gone []int // places on the shelf of the games that are not in the new catalog
		for place, entry := range shelf {
			bggID, known := previousToBGG[entry.GameID]
			if !known {
				return nil, nil, fmt.Errorf("user %q: game %d is not in the earlier fixture", user.Username, entry.GameID)
			}
			newID, stays := bggToNew[bggID]
			if !stays {
				gone = append(gone, place)
				continue
			}
			shelf[place].GameID = newID
			onShelf[newID] = true
		}

		free := make([]int64, 0, catalogSize)
		for id := int64(1); id <= int64(catalogSize); id++ {
			if !onShelf[id] {
				free = append(free, id)
			}
		}
		for _, place := range gone {
			choice := random.IntN(len(free))
			shelf[place].GameID = free[choice]
			free = slices.Delete(free, choice, choice+1)
		}

		user.Shelf = shelf
		remapped = append(remapped, user)
		summaries = append(summaries, shelfSummary{Username: user.Username, Kept: len(shelf) - len(gone), Replaced: len(gone)})
	}
	return remapped, summaries, nil
}
