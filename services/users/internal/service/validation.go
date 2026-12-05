package service

import (
	"fmt"
	"strconv"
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

// maxLookupUsernameLength only guards against absurd input: the registration rules (and with
// them the usernames of existing accounts) may change, so a lookup does not apply them.
const maxLookupUsernameLength = 100

// validateUserRef checks that a user is identified by a positive id or by a username. A
// non-zero id wins over the username. The username is used exactly as given (nothing is
// trimmed), and only malformed input is rejected: empty, not valid UTF-8, containing a NUL
// byte, or absurdly long. A name that cannot exist is just "not found".
func validateUserRef(ref domain.UserRef) (domain.UserRef, error) {
	switch {
	case ref.ID < 0:
		return domain.UserRef{}, invalidArgument("invalid user id")
	case ref.ID > 0:
		return domain.UserRef{ID: ref.ID}, nil
	case ref.Username == "":
		return domain.UserRef{}, invalidArgument("user id or username is required")
	}

	if err := validateWellFormedText("username", ref.Username); err != nil {
		return domain.UserRef{}, err
	}
	if length := utf8.RuneCountInString(ref.Username); length > maxLookupUsernameLength {
		return domain.UserRef{}, invalidArgument(fmt.Sprintf("username is too long: %d characters, at most %d", length, maxLookupUsernameLength))
	}
	return domain.UserRef{Username: ref.Username}, nil
}

// validatePaging rejects negative paging values. Zero means "default", and a page size above
// the maximum is cut down by the repository.
func validatePaging(limit int32, offset int32) error {
	if limit < 0 || offset < 0 {
		return invalidArgument("limit and offset must not be negative")
	}
	return nil
}

// validateShelfSection accepts only the sections a game can be in.
func validateShelfSection(section domain.ShelfSection) error {
	if section != domain.ShelfSectionOwned && section != domain.ShelfSectionWishlist {
		return invalidArgument("section must be owned or wishlist")
	}
	return nil
}

// validateUsername checks a username without changing it: 3-32 ASCII letters, digits and
// '_', '.', '-', with no whitespace anywhere. The error says what is wrong, so that the client
// can fix the value.
func validateUsername(username string) error {
	if err := validateValidUTF8("username", username); err != nil {
		return err
	}
	if strings.IndexFunc(username, unicode.IsSpace) >= 0 {
		return invalidArgument("username must not contain whitespace")
	}

	if length := utf8.RuneCountInString(username); length < minUsernameLength || length > maxUsernameLength {
		return invalidArgument(fmt.Sprintf("username must have %d-%d characters, got %d", minUsernameLength, maxUsernameLength, length))
	}

	for _, character := range username {
		if !isAllowedUsernameCharacter(character) {
			return invalidArgument(fmt.Sprintf("username may contain only ASCII letters, digits, '_', '.' and '-' (found %s)", strconv.QuoteRune(character)))
		}
	}

	return nil
}

func isAllowedUsernameCharacter(character rune) bool {
	return (character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z') ||
		(character >= '0' && character <= '9') || character == '_' || character == '.' || character == '-'
}

// validateSingleLineText checks a one-line value (display name, country) without changing it:
// valid UTF-8, no control characters or line breaks, no whitespace at either end, and at most
// maxLength characters (not bytes). An empty value is valid.
func validateSingleLineText(fieldName string, text string, maxLength int) error {
	if err := validateValidUTF8(fieldName, text); err != nil {
		return err
	}
	if strings.IndexFunc(text, isControlOrLineSeparator) >= 0 {
		return invalidArgument(fieldName + " must not contain control characters or line breaks")
	}
	if strings.TrimSpace(text) != text {
		return invalidArgument(fieldName + " must not start or end with whitespace")
	}
	return validateTextLength(fieldName, text, maxLength)
}

// validateMultiLineText checks free text (bio, notes) without changing it: valid UTF-8, no
// control characters other than line breaks and tabs, and at most maxLength characters.
func validateMultiLineText(fieldName string, text string, maxLength int) error {
	if err := validateValidUTF8(fieldName, text); err != nil {
		return err
	}
	for _, character := range text {
		if unicode.IsControl(character) && character != '\n' && character != '\r' && character != '\t' {
			return invalidArgument(fieldName + " must not contain control characters")
		}
	}
	return validateTextLength(fieldName, text, maxLength)
}

func validateTextLength(fieldName string, text string, maxLength int) error {
	if length := utf8.RuneCountInString(text); length > maxLength {
		return invalidArgument(fmt.Sprintf("%s is too long: %d characters, at most %d", fieldName, length, maxLength))
	}
	return nil
}

// isControlOrLineSeparator is true for control characters (which include \n, \r and NUL) and
// for the Unicode line and paragraph separators U+2028 and U+2029, which break a line too.
func isControlOrLineSeparator(character rune) bool {
	return unicode.IsControl(character) || character == '\u2028' || character == '\u2029'
}

func validateValidUTF8(fieldName string, text string) error {
	if !utf8.ValidString(text) {
		return invalidArgument(fieldName + " is not valid UTF-8")
	}
	return nil
}

// validateWellFormedText rejects what the database cannot store: invalid UTF-8 and NUL bytes.
func validateWellFormedText(fieldName string, text string) error {
	if err := validateValidUTF8(fieldName, text); err != nil {
		return err
	}
	if strings.ContainsRune(text, 0) {
		return invalidArgument(fieldName + " must not contain a NUL byte")
	}
	return nil
}
