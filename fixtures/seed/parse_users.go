package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Limits of the users schema (see services/users/migrations); a fixture that breaks them
// would fail in the middle of the load, so the parser checks them up front.
const (
	maxDisplayNameLength = 100
	maxBioLength         = 1000
	maxCountryLength     = 100
	maxNotesLength       = 1000
	minRating            = 1
	maxRating            = 10
)

// usernamePattern is the rule of the users service: 3-32 ASCII letters, digits, '_', '.', '-'.
var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{3,32}$`)

// user is a row of the users table together with its shelf, ready to be inserted.
type user struct {
	ID          int64
	Username    string
	DisplayName string
	Bio         string
	Country     string
	JoinedAt    time.Time
	IsActive    bool
	Shelf       []shelfItem
}

// shelfItem is a row of the shelf_items table (the user comes from the owner).
type shelfItem struct {
	GameID  int64
	Section string // owned or wishlist
	Rating  *int32
	Notes   *string
	AddedAt time.Time
}

type usersFixtureFile struct {
	Users []fixtureUser `json:"users"`
}

type fixtureUser struct {
	ID          *int64             `json:"id"`
	Username    string             `json:"username"`
	DisplayName string             `json:"display_name"`
	Bio         string             `json:"bio"`
	Country     string             `json:"country"`
	JoinedAt    string             `json:"joined_at"`
	IsActive    *bool              `json:"is_active"`
	Shelf       []fixtureShelfItem `json:"shelf"`
}

type fixtureShelfItem struct {
	GameID  int64   `json:"game_id"`
	Section string  `json:"section"`
	Rating  *int32  `json:"rating"`
	Notes   *string `json:"notes"`
	AddedAt string  `json:"added_at"`
}

// parseUsers reads the users fixture and maps it to rows of the users and shelf_items tables.
// The format is strict: a field that the format does not know (for example a leftover e-mail
// of the old shape) is an error.
func parseUsers(reader io.Reader) ([]user, error) {
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()

	var file usersFixtureFile
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("decode fixture: %w", err)
	}
	if len(file.Users) == 0 {
		return nil, errors.New("fixture contains no users")
	}

	users := make([]user, 0, len(file.Users))
	seenIDs := map[int64]bool{}
	seenUsernames := map[string]bool{}

	for position, fixtureEntry := range file.Users {
		parsedUser, err := parseUser(fixtureEntry)
		if err != nil {
			return nil, fmt.Errorf("user %s: %w", describeFixtureUser(position, fixtureEntry), err)
		}

		if seenIDs[parsedUser.ID] {
			return nil, fmt.Errorf("duplicate id %d (user %q)", parsedUser.ID, parsedUser.Username)
		}
		seenIDs[parsedUser.ID] = true

		// the database compares usernames case-insensitively
		lowercaseUsername := strings.ToLower(parsedUser.Username)
		if seenUsernames[lowercaseUsername] {
			return nil, fmt.Errorf("duplicate username %q (compared case-insensitively), user id %d", parsedUser.Username, parsedUser.ID)
		}
		seenUsernames[lowercaseUsername] = true

		users = append(users, parsedUser)
	}

	return users, nil
}

func describeFixtureUser(position int, fixtureEntry fixtureUser) string {
	if fixtureEntry.ID == nil {
		return fmt.Sprintf("#%d (%q)", position+1, fixtureEntry.Username)
	}
	return fmt.Sprintf("%d (%q)", *fixtureEntry.ID, fixtureEntry.Username)
}

func parseUser(fixtureEntry fixtureUser) (user, error) {
	switch {
	case fixtureEntry.ID == nil || *fixtureEntry.ID <= 0:
		return user{}, errors.New("id is required and must be positive")
	case fixtureEntry.IsActive == nil:
		return user{}, errors.New("is_active is required")
	}
	if err := checkUsername(fixtureEntry.Username); err != nil {
		return user{}, err
	}
	if err := checkSingleLineText("display_name", fixtureEntry.DisplayName, maxDisplayNameLength); err != nil {
		return user{}, err
	}
	if err := checkMultiLineText("bio", fixtureEntry.Bio, maxBioLength); err != nil {
		return user{}, err
	}
	if err := checkSingleLineText("country", fixtureEntry.Country, maxCountryLength); err != nil {
		return user{}, err
	}

	joinedAt, err := parseTimestamp("joined_at", fixtureEntry.JoinedAt)
	if err != nil {
		return user{}, err
	}

	shelf, err := parseShelf(fixtureEntry.Shelf)
	if err != nil {
		return user{}, err
	}

	return user{
		ID:          *fixtureEntry.ID,
		Username:    fixtureEntry.Username,
		DisplayName: fixtureEntry.DisplayName,
		Bio:         fixtureEntry.Bio,
		Country:     fixtureEntry.Country,
		JoinedAt:    joinedAt,
		IsActive:    *fixtureEntry.IsActive,
		Shelf:       shelf,
	}, nil
}

func parseShelf(fixtureItems []fixtureShelfItem) ([]shelfItem, error) {
	shelf := make([]shelfItem, 0, len(fixtureItems))
	seenGames := map[int64]bool{}

	for _, fixtureItem := range fixtureItems {
		switch {
		case fixtureItem.GameID <= 0:
			return nil, fmt.Errorf("shelf: game_id %d is invalid", fixtureItem.GameID)
		case seenGames[fixtureItem.GameID]:
			return nil, fmt.Errorf("shelf: game %d is on the shelf twice (a game is in exactly one section)", fixtureItem.GameID)
		case fixtureItem.Section != "owned" && fixtureItem.Section != "wishlist":
			return nil, fmt.Errorf("shelf: game %d has section %q, want owned or wishlist", fixtureItem.GameID, fixtureItem.Section)
		case fixtureItem.Rating != nil && (*fixtureItem.Rating < minRating || *fixtureItem.Rating > maxRating):
			return nil, fmt.Errorf("shelf: game %d has rating %d, want %d-%d or no rating", fixtureItem.GameID, *fixtureItem.Rating, minRating, maxRating)
		case fixtureItem.Notes != nil && *fixtureItem.Notes == "":
			return nil, fmt.Errorf("shelf: game %d has empty notes, leave notes out instead", fixtureItem.GameID)
		}
		if fixtureItem.Notes != nil {
			if err := checkMultiLineText("notes", *fixtureItem.Notes, maxNotesLength); err != nil {
				return nil, fmt.Errorf("shelf: game %d: %w", fixtureItem.GameID, err)
			}
		}
		seenGames[fixtureItem.GameID] = true

		addedAt, err := parseTimestamp("added_at", fixtureItem.AddedAt)
		if err != nil {
			return nil, fmt.Errorf("shelf: game %d: %w", fixtureItem.GameID, err)
		}

		shelf = append(shelf, shelfItem{
			GameID: fixtureItem.GameID, Section: fixtureItem.Section,
			Rating: fixtureItem.Rating, Notes: fixtureItem.Notes, AddedAt: addedAt,
		})
	}

	return shelf, nil
}

// parseTimestamp reads an RFC 3339 timestamp and returns it in UTC.
func parseTimestamp(fieldName string, text string) (time.Time, error) {
	timestamp, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		return time.Time{}, fmt.Errorf("%s %q is not an RFC 3339 timestamp (like 2024-03-01T10:00:00Z)", fieldName, text)
	}
	return timestamp.UTC(), nil
}

// The text rules below are those of the users service (internal/service/validation.go), which
// lives in another module and cannot be imported. A fixture that breaks them would load
// users that the service itself would never accept.

func checkUsername(username string) error {
	if !usernamePattern.MatchString(username) {
		return fmt.Errorf("username %q is invalid: 3-32 ASCII letters, digits, '_', '.' and '-' are allowed", username)
	}
	return nil
}

// checkSingleLineText accepts a one-line value: no control characters or line breaks, no
// whitespace at either end, and at most maxLength characters.
func checkSingleLineText(fieldName string, text string, maxLength int) error {
	if strings.IndexFunc(text, isControlOrLineSeparator) >= 0 {
		return fmt.Errorf("%s must not contain control characters or line breaks", fieldName)
	}
	if strings.TrimSpace(text) != text {
		return fmt.Errorf("%s must not start or end with whitespace", fieldName)
	}
	return checkTextLength(fieldName, text, maxLength)
}

// checkMultiLineText accepts free text: no control characters other than line breaks and
// tabs, and at most maxLength characters.
func checkMultiLineText(fieldName string, text string, maxLength int) error {
	for _, character := range text {
		if unicode.IsControl(character) && character != '\n' && character != '\r' && character != '\t' {
			return fmt.Errorf("%s must not contain control characters (NUL included)", fieldName)
		}
	}
	return checkTextLength(fieldName, text, maxLength)
}

func checkTextLength(fieldName string, text string, maxLength int) error {
	if length := utf8.RuneCountInString(text); length > maxLength {
		return fmt.Errorf("%s is too long: %d characters, at most %d", fieldName, length, maxLength)
	}
	return nil
}

func isControlOrLineSeparator(character rune) bool {
	return unicode.IsControl(character) || character == '\u2028' || character == '\u2029'
}
