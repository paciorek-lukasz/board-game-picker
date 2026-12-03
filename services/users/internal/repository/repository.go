package repository

import (
	"context"
	"errors"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrAlreadyExists = errors.New("already exists")
	// ErrUserArchived is returned when a shelf is changed for an archived user.
	ErrUserArchived = errors.New("user is archived")
)

// ShelfFilters selects a page of a user's shelf, newest first.
type ShelfFilters struct {
	Section domain.ShelfSection // empty = both sections
	Limit   int32               // page size: 0 or less = 50, at most 500
	Offset  int32               // items to skip; negative = 0
}

// UserFilters selects and orders users for GetUsers. All filters are optional and combined with AND.
type UserFilters struct {
	UsernameContains string            // case-insensitive fragment of the username
	Countries        []string          // the user's country is one of these (case-insensitive)
	IsActive         *bool             // nil = all users, true = active only, false = archived only
	Limit            int32             // page size: 0 or less = 50, at most 500
	Offset           int32             // users to skip; negative = 0
	SortBy           domain.UserSortBy // default: by id; ties are always broken by id
	SortOrder        domain.SortOrder  // default: ascending
}

type Repository interface {
	AddUser(ctx context.Context, newUser *domain.NewUser) (*domain.User, error)
	GetUser(ctx context.Context, ref domain.UserRef) (*domain.User, error)
	// UpdateUser changes only the fields that are set in the update and returns the stored user.
	UpdateUser(ctx context.Context, ref domain.UserRef, userUpdate *domain.UserUpdate) (*domain.User, error)
	// ArchiveUser sets is_active=false and keeps the user and the shelf. It is idempotent:
	// archived is true only when the user was active before the call.
	ArchiveUser(ctx context.Context, ref domain.UserRef) (archived bool, err error)
	// GetUsers returns the requested page of users and the total number of users matching the
	// filters (ignoring paging). Both come from one consistent snapshot.
	GetUsers(ctx context.Context, filters *UserFilters) (users []*domain.User, total int64, err error)

	// AddToShelf puts a game into a section of the user's shelf, or changes the item that is
	// already there (merge semantics, see domain.ShelfItemInput). Moving a game to another
	// section sets a new added_at. ErrNotFound: no such user. ErrUserArchived: archived user.
	AddToShelf(ctx context.Context, ref domain.UserRef, section domain.ShelfSection, input *domain.ShelfItemInput) (*domain.ShelfItem, error)
	// RemoveFromShelf is idempotent: removed is true only when the game was on the shelf.
	RemoveFromShelf(ctx context.Context, ref domain.UserRef, gameID int64) (removed bool, err error)
	// GetShelf returns a page of the shelf (added_at descending, then game_id) and the number
	// of items matching the section filter. Works for archived users.
	GetShelf(ctx context.Context, ref domain.UserRef, filters *ShelfFilters) (items []*domain.ShelfItem, total int64, err error)
	// GetUserWithShelf returns the user together with a page of the shelf and the shelf total,
	// all read from one consistent snapshot. Works for archived users.
	GetUserWithShelf(ctx context.Context, ref domain.UserRef, filters *ShelfFilters) (user *domain.User, items []*domain.ShelfItem, shelfTotal int64, err error)
}
