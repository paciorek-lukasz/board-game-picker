package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

// validUserFixture is a user object of the fixture file as a generic map, so that a test can
// break one field and leave the rest valid.
func validUserFixture(id int, username string) map[string]any {
	return map[string]any{
		"id":           id,
		"username":     username,
		"display_name": "Anna Kowalska",
		"bio":          "Plays co-ops.",
		"country":      "Poland",
		"joined_at":    "2024-03-01T10:00:00Z",
		"is_active":    true,
		"shelf": []any{
			map[string]any{"game_id": 11, "section": "owned", "rating": 8, "notes": "great", "added_at": "2025-01-02T03:04:05Z"},
		},
	}
}

func fixtureJSON(t *testing.T, users ...map[string]any) string {
	t.Helper()
	encoded, err := json.Marshal(map[string]any{"users": users})
	if err != nil {
		t.Fatalf("encode fixture: %v", err)
	}
	return string(encoded)
}

func TestParseUsers_MapsAllFields(t *testing.T) {
	input := fixtureJSON(t, map[string]any{
		"id": 7, "username": "Anna_K", "display_name": "Żaneta Łukasiewicz", "bio": "line one\nline two", "country": "Poland",
		"joined_at": "2024-03-01T11:00:00+01:00", "is_active": false,
		"shelf": []any{
			map[string]any{"game_id": 11, "section": "owned", "rating": 8, "notes": "great\nwith four", "added_at": "2025-01-02T03:04:05Z"},
			map[string]any{"game_id": 12, "section": "wishlist", "added_at": "2025-02-03T04:05:06.123Z"},
		},
	})

	got, err := parseUsers(strings.NewReader(input))
	if err != nil {
		t.Fatalf("parseUsers: %v", err)
	}

	want := []user{{
		ID: 7, Username: "Anna_K", DisplayName: "Żaneta Łukasiewicz", Bio: "line one\nline two", Country: "Poland",
		JoinedAt: time.Date(2024, 3, 1, 10, 0, 0, 0, time.UTC), IsActive: false,
		Shelf: []shelfItem{
			{GameID: 11, Section: "owned", Rating: ptr(int32(8)), Notes: ptr("great\nwith four"), AddedAt: time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)},
			{GameID: 12, Section: "wishlist", AddedAt: time.Date(2025, 2, 3, 4, 5, 6, 123000000, time.UTC)}, // no rating, no notes
		},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseUsers = %+v, want %+v", got, want)
	}
}

func TestParseUsers_AUserWithoutAShelfIsValid(t *testing.T) {
	withoutShelf := validUserFixture(1, "anna")
	delete(withoutShelf, "shelf")
	withEmptyShelf := validUserFixture(2, "bartek")
	withEmptyShelf["shelf"] = []any{}
	withNullShelf := validUserFixture(3, "celina")
	withNullShelf["shelf"] = nil

	got, err := parseUsers(strings.NewReader(fixtureJSON(t, withoutShelf, withEmptyShelf, withNullShelf)))
	if err != nil {
		t.Fatalf("parseUsers: %v", err)
	}

	for _, parsedUser := range got {
		if len(parsedUser.Shelf) != 0 {
			t.Errorf("user %q has shelf %+v, want an empty one", parsedUser.Username, parsedUser.Shelf)
		}
	}
}

func TestParseUsers_RejectsInvalidFixtures(t *testing.T) {
	tests := []struct {
		name            string
		input           func(t *testing.T) string
		wantMessagePart string
	}{
		{"not JSON", func(*testing.T) string { return "{" }, "decode"},
		{"no users", func(t *testing.T) string { return fixtureJSON(t) }, "no users"},
		{"the old shape (unknown field)", func(t *testing.T) string {
			oldUser := validUserFixture(1, "anna")
			oldUser["email"] = "anna@example.com"
			return fixtureJSON(t, oldUser)
		}, "email"},
		{"missing id", func(t *testing.T) string {
			brokenUser := validUserFixture(1, "anna")
			delete(brokenUser, "id")
			return fixtureJSON(t, brokenUser)
		}, "id"},
		{"duplicate id", func(t *testing.T) string {
			return fixtureJSON(t, validUserFixture(1, "anna"), validUserFixture(1, "bartek"))
		}, "duplicate id 1"},
		{"empty username", func(t *testing.T) string { return fixtureJSON(t, validUserFixture(1, "")) }, "username"},
		{"usernames that differ only in case", func(t *testing.T) string {
			return fixtureJSON(t, validUserFixture(1, "Anna"), validUserFixture(2, "aNNA"))
		}, "duplicate username"},
		{"display name too long", func(t *testing.T) string {
			brokenUser := validUserFixture(1, "anna")
			brokenUser["display_name"] = strings.Repeat("ż", 101)
			return fixtureJSON(t, brokenUser)
		}, "display_name"},
		{"bio too long", func(t *testing.T) string {
			brokenUser := validUserFixture(1, "anna")
			brokenUser["bio"] = strings.Repeat("a", 1001)
			return fixtureJSON(t, brokenUser)
		}, "bio"},
		{"country too long", func(t *testing.T) string {
			brokenUser := validUserFixture(1, "anna")
			brokenUser["country"] = strings.Repeat("a", 101)
			return fixtureJSON(t, brokenUser)
		}, "country"},
		{"username with a space", func(t *testing.T) string { return fixtureJSON(t, validUserFixture(1, "anna kowalska")) }, "username"},
		{"username with a letter outside ASCII", func(t *testing.T) string { return fixtureJSON(t, validUserFixture(1, "Łukasz")) }, "username"},
		{"username too short", func(t *testing.T) string { return fixtureJSON(t, validUserFixture(1, "ab")) }, "username"},
		{"username too long", func(t *testing.T) string { return fixtureJSON(t, validUserFixture(1, strings.Repeat("a", 33))) }, "username"},
		{"NUL byte in the bio", func(t *testing.T) string {
			brokenUser := validUserFixture(1, "anna")
			brokenUser["bio"] = "a\u0000b"
			return fixtureJSON(t, brokenUser)
		}, "bio"},
		{"control character in the bio", func(t *testing.T) string {
			brokenUser := validUserFixture(1, "anna")
			brokenUser["bio"] = "bell\u0007"
			return fixtureJSON(t, brokenUser)
		}, "bio"},
		{"line break in the display name", func(t *testing.T) string {
			brokenUser := validUserFixture(1, "anna")
			brokenUser["display_name"] = "Anna\nK."
			return fixtureJSON(t, brokenUser)
		}, "display_name"},
		{"Unicode line separator in the display name", func(t *testing.T) string {
			brokenUser := validUserFixture(1, "anna")
			brokenUser["display_name"] = "Anna\u2028K."
			return fixtureJSON(t, brokenUser)
		}, "display_name"},
		{"display name with surrounding whitespace", func(t *testing.T) string {
			brokenUser := validUserFixture(1, "anna")
			brokenUser["display_name"] = " Anna"
			return fixtureJSON(t, brokenUser)
		}, "display_name"},
		{"country with surrounding whitespace", func(t *testing.T) string {
			brokenUser := validUserFixture(1, "anna")
			brokenUser["country"] = "Poland "
			return fixtureJSON(t, brokenUser)
		}, "country"},
		{"control character in notes", func(t *testing.T) string {
			return fixtureJSON(t, userWithShelfItem(map[string]any{"game_id": 11, "section": "owned", "notes": "bell\u0007", "added_at": "2025-01-02T03:04:05Z"}))
		}, "notes"},
		{"bad joined_at", func(t *testing.T) string {
			brokenUser := validUserFixture(1, "anna")
			brokenUser["joined_at"] = "2024-03-01 10:00:00"
			return fixtureJSON(t, brokenUser)
		}, "joined_at"},
		{"missing is_active", func(t *testing.T) string {
			brokenUser := validUserFixture(1, "anna")
			delete(brokenUser, "is_active")
			return fixtureJSON(t, brokenUser)
		}, "is_active"},
		{"unknown section", func(t *testing.T) string {
			return fixtureJSON(t, userWithShelfItem(map[string]any{"game_id": 11, "section": "borrowed", "added_at": "2025-01-02T03:04:05Z"}))
		}, "section"},
		{"bad game id", func(t *testing.T) string {
			return fixtureJSON(t, userWithShelfItem(map[string]any{"game_id": 0, "section": "owned", "added_at": "2025-01-02T03:04:05Z"}))
		}, "game_id"},
		{"rating above 10", func(t *testing.T) string {
			return fixtureJSON(t, userWithShelfItem(map[string]any{"game_id": 11, "section": "owned", "rating": 11, "added_at": "2025-01-02T03:04:05Z"}))
		}, "rating"},
		{"rating 0", func(t *testing.T) string {
			return fixtureJSON(t, userWithShelfItem(map[string]any{"game_id": 11, "section": "owned", "rating": 0, "added_at": "2025-01-02T03:04:05Z"}))
		}, "rating"},
		{"empty notes", func(t *testing.T) string {
			return fixtureJSON(t, userWithShelfItem(map[string]any{"game_id": 11, "section": "owned", "notes": "", "added_at": "2025-01-02T03:04:05Z"}))
		}, "notes"},
		{"notes too long", func(t *testing.T) string {
			return fixtureJSON(t, userWithShelfItem(map[string]any{"game_id": 11, "section": "owned", "notes": strings.Repeat("a", 1001), "added_at": "2025-01-02T03:04:05Z"}))
		}, "notes"},
		{"missing added_at", func(t *testing.T) string {
			return fixtureJSON(t, userWithShelfItem(map[string]any{"game_id": 11, "section": "owned"}))
		}, "added_at"},
		{"the same game twice on one shelf", func(t *testing.T) string {
			return fixtureJSON(t, userWithShelfItem(
				map[string]any{"game_id": 11, "section": "owned", "added_at": "2025-01-02T03:04:05Z"},
				map[string]any{"game_id": 11, "section": "wishlist", "added_at": "2025-01-02T03:04:05Z"}))
		}, "game 11"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := parseUsers(strings.NewReader(testCase.input(t)))

			if err == nil || !strings.Contains(err.Error(), testCase.wantMessagePart) {
				t.Errorf("err = %v, want an error that mentions %q", err, testCase.wantMessagePart)
			}
		})
	}
}

func TestParseUsers_FreeTextMayHaveSeveralLinesAndTabs(t *testing.T) {
	multiLineUser := userWithShelfItem(map[string]any{"game_id": 11, "section": "owned", "notes": "one\n\ttwo\r\nthree", "added_at": "2025-01-02T03:04:05Z"})
	multiLineUser["bio"] = "line one\n\tindented\r\nline three"

	if _, err := parseUsers(strings.NewReader(fixtureJSON(t, multiLineUser))); err != nil {
		t.Errorf("parseUsers: %v, want line breaks and tabs accepted in bio and notes", err)
	}
}

func TestParseUsers_ErrorsNameTheUser(t *testing.T) {
	brokenUser := validUserFixture(5, "anna")
	brokenUser["bio"] = strings.Repeat("a", 1001)

	_, err := parseUsers(strings.NewReader(fixtureJSON(t, validUserFixture(4, "bartek"), brokenUser)))

	if err == nil || !strings.Contains(err.Error(), "user 5") || !strings.Contains(err.Error(), "anna") {
		t.Errorf("err = %v, want it to point at user 5 (anna)", err)
	}
}

func userWithShelfItem(items ...map[string]any) map[string]any {
	userWithShelf := validUserFixture(1, "anna")
	shelf := make([]any, 0, len(items))
	for _, item := range items {
		shelf = append(shelf, item)
	}
	userWithShelf["shelf"] = shelf
	return userWithShelf
}
