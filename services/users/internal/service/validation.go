package service

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
)

const (
	minUsernameLength    = 3
	maxUsernameLength    = 32
	maxDisplayNameLength = 100
	maxBioLength         = 1000
	maxCountryLength     = 100
)

func invalidArgument(message string) error {
	return status.Error(codes.InvalidArgument, message)
}

// trimAndValidateUsername returns the username without surrounding whitespace. It must have
// 3-32 characters: letters (any alphabet), digits and '_', '.', '-'.
func trimAndValidateUsername(username string) (string, error) {
	trimmedUsername := strings.TrimSpace(username)

	length := utf8.RuneCountInString(trimmedUsername)
	if length < minUsernameLength || length > maxUsernameLength {
		return "", invalidArgument("username must have 3-32 characters")
	}

	for _, character := range trimmedUsername {
		if !unicode.IsLetter(character) && !unicode.IsDigit(character) && character != '_' && character != '.' && character != '-' {
			return "", invalidArgument("username may contain only letters, digits, '_', '.' and '-'")
		}
	}

	return trimmedUsername, nil
}

// trimAndValidateText returns the text without surrounding whitespace; it may have at most
// maxLength characters (not bytes).
func trimAndValidateText(fieldName string, text string, maxLength int) (string, error) {
	trimmedText := strings.TrimSpace(text)

	if utf8.RuneCountInString(trimmedText) > maxLength {
		return "", invalidArgument(fieldName + " is too long")
	}

	return trimmedText, nil
}

// normalizeUserRef checks that a user is identified by a positive id or by a non-empty
// username (surrounding whitespace removed). A non-zero id wins over the username. Usernames
// are not checked against the registration rules: an unknown name is just "not found".
func normalizeUserRef(ref domain.UserRef) (domain.UserRef, error) {
	switch {
	case ref.ID < 0:
		return domain.UserRef{}, invalidArgument("invalid user id")
	case ref.ID > 0:
		return domain.UserRef{ID: ref.ID}, nil
	}

	username := strings.TrimSpace(ref.Username)
	if username == "" {
		return domain.UserRef{}, invalidArgument("user id or username is required")
	}
	return domain.UserRef{Username: username}, nil
}

// validatePaging rejects negative paging values. Zero means "default", and a page size above
// the maximum is cut down by the repository.
func validatePaging(limit int32, offset int32) error {
	if limit < 0 || offset < 0 {
		return invalidArgument("limit and offset must not be negative")
	}
	return nil
}

// trimAndValidateOptionalText is trimAndValidateText for a field that may be left out: nil
// stays nil (do not change), anything else is trimmed and checked.
func trimAndValidateOptionalText(fieldName string, text *string, maxLength int) (*string, error) {
	if text == nil {
		return nil, nil
	}

	trimmedText, err := trimAndValidateText(fieldName, *text, maxLength)
	if err != nil {
		return nil, err
	}
	return &trimmedText, nil
}

// validateShelfSection accepts only the sections a game can be in.
func validateShelfSection(section domain.ShelfSection) error {
	if section != domain.ShelfSectionOwned && section != domain.ShelfSectionWishlist {
		return invalidArgument("section must be owned or wishlist")
	}
	return nil
}
