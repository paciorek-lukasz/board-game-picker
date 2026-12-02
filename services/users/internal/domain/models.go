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
