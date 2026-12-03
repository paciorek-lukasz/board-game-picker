package domain

import "time"

// User is a public profile. Credentials, e-mail and roles belong to the auth service.
type User struct {
	ID          int64
	Username    string
	DisplayName string
	Bio         string
	Country     string
	JoinedAt    time.Time
	IsActive    bool // false = archived
}

// NewUser holds the fields a caller chooses when creating a user.
type NewUser struct {
	Username    string
	DisplayName string
	Bio         string
	Country     string
}

// UserRef identifies a user by id or by username (case-insensitive). Exactly one is set:
// a non-zero ID wins, otherwise the Username is used.
type UserRef struct {
	ID       int64
	Username string
}

// UserUpdate is a partial update: a nil field means "do not change". An empty string is a
// value like any other and clears the field.
type UserUpdate struct {
	DisplayName *string
	Bio         *string
	Country     *string
	IsActive    *bool // false archives, true restores
}

type UserSortBy int32

const (
	UserSortByUnspecified UserSortBy = 0 // by id
	UserSortByUsername    UserSortBy = 1 // case-insensitive
	UserSortByJoinedAt    UserSortBy = 2
)

type SortOrder int32

const (
	SortOrderUnspecified SortOrder = 0 // ascending
	SortOrderAsc         SortOrder = 1
	SortOrderDesc        SortOrder = 2
)

// ShelfSection says where a game is on the shelf. A game is in exactly one section.
type ShelfSection string

const (
	ShelfSectionOwned    ShelfSection = "owned"
	ShelfSectionWishlist ShelfSection = "wishlist"
)

type ShelfItem struct {
	GameID  int64 // id of a game in the catalog service
	Section ShelfSection
	Rating  *int32 // 1-10, nil = not rated
	AddedAt time.Time
	Notes   *string // nil = no notes
}

// ShelfItemInput holds the fields a caller sets when adding or changing a shelf item.
// Merge semantics: nil keeps the stored value (a new item starts without it); Rating 0
// and Notes "" clear the stored value.
type ShelfItemInput struct {
	GameID int64
	Rating *int32
	Notes  *string
}
