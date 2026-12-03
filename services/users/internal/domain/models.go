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

// GetUsersRequest selects and orders users. All filters are optional and combined with AND.
type GetUsersRequest struct {
	UsernameContains string
	Countries        []string
	IsActive         *bool // nil = all users, true = active only, false = archived only
	Limit            int32 // 0 = default page size
	Offset           int32
	SortBy           UserSortBy
	SortOrder        SortOrder
}

type GetUsersResponse struct {
	Users []*User
	Total int64 // all users matching the filters, ignoring Limit and Offset
}

// GetUserRequest asks for one user, optionally with a page of the shelf.
type GetUserRequest struct {
	Ref          UserRef
	IncludeShelf bool
	ShelfLimit   int32 // 0 = default page size
	ShelfOffset  int32
}

type GetUserResponse struct {
	User       *User
	Shelf      []*ShelfItem // only with IncludeShelf
	ShelfTotal int64        // only with IncludeShelf: all items on the shelf
}

type GetShelfRequest struct {
	Ref     UserRef
	Section ShelfSection // empty = both sections
	Limit   int32        // 0 = default page size
	Offset  int32
}

type GetShelfResponse struct {
	Items []*ShelfItem
	Total int64 // all items in the requested section(s), ignoring Limit and Offset
}
