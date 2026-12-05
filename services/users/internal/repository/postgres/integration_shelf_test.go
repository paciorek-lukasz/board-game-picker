//go:build integration

package postgres

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/repository"
)

// addUserForShelfTest creates an active user through the repository and returns a reference to it.
func addUserForShelfTest(t *testing.T, repo repository.Repository, username string) domain.UserRef {
	t.Helper()

	user, err := repo.AddUser(context.Background(), &domain.NewUser{Username: username})
	if err != nil {
		t.Fatalf("AddUser %q: %v", username, err)
	}
	return domain.UserRef{ID: user.ID}
}

func TestIntegration_AddToShelf_StoresNewItems(t *testing.T) {
	ctx := context.Background()
	repo := NewPostgresRepository(newTestPoolWithEmptyUsersTable(t))
	anna := addUserForShelfTest(t, repo, "Anna")

	owned, err := repo.AddToShelf(ctx, anna, domain.ShelfSectionOwned,
		&domain.ShelfItemInput{GameID: 100, Rating: int32Ptr(8), Notes: stringPtr("Great with four players")})
	if err != nil {
		t.Fatalf("AddToShelf owned: %v", err)
	}
	if owned.GameID != 100 || owned.Section != domain.ShelfSectionOwned ||
		owned.Rating == nil || *owned.Rating != 8 || owned.Notes == nil || *owned.Notes != "Great with four players" {
		t.Errorf("returned item = %+v, want the stored owned item 100 rated 8 with notes", owned)
	}
	if sinceAdded := time.Since(owned.AddedAt); sinceAdded < -clockSkewTolerance || sinceAdded > time.Minute {
		t.Errorf("AddedAt = %v, want the time of adding set by the database", owned.AddedAt)
	}

	// no rating and no notes given: both stay empty
	wishlisted, err := repo.AddToShelf(ctx, anna, domain.ShelfSectionWishlist, &domain.ShelfItemInput{GameID: 200})
	if err != nil {
		t.Fatalf("AddToShelf wishlist: %v", err)
	}
	if wishlisted.Section != domain.ShelfSectionWishlist || wishlisted.Rating != nil || wishlisted.Notes != nil {
		t.Errorf("returned item = %+v, want a wishlist item without rating and notes", wishlisted)
	}

	items, total, err := repo.GetShelf(ctx, anna, nil)
	if err != nil {
		t.Fatalf("GetShelf: %v", err)
	}
	if total != 2 || len(items) != 2 {
		t.Fatalf("GetShelf returned %d items, total %d; want 2 and 2", len(items), total)
	}
	storedByGame := map[int64]*domain.ShelfItem{}
	for _, item := range items {
		storedByGame[item.GameID] = item
	}
	if got := storedByGame[100]; got == nil || got.Section != domain.ShelfSectionOwned || got.Rating == nil || *got.Rating != 8 ||
		got.Notes == nil || *got.Notes != "Great with four players" || !got.AddedAt.Equal(owned.AddedAt) {
		t.Errorf("stored item 100 = %+v, want %+v", got, owned)
	}
	if got := storedByGame[200]; got == nil || got.Section != domain.ShelfSectionWishlist || got.Rating != nil || got.Notes != nil {
		t.Errorf("stored item 200 = %+v, want a wishlist item without rating and notes", got)
	}
}

func TestIntegration_AddToShelf_MergesFieldsOfAnExistingItem(t *testing.T) {
	ctx := context.Background()
	repo := NewPostgresRepository(newTestPoolWithEmptyUsersTable(t))
	anna := addUserForShelfTest(t, repo, "Anna")

	if _, err := repo.AddToShelf(ctx, anna, domain.ShelfSectionOwned,
		&domain.ShelfItemInput{GameID: 100, Rating: int32Ptr(8), Notes: stringPtr("first notes")}); err != nil {
		t.Fatalf("AddToShelf: %v", err)
	}

	tests := []struct {
		name       string
		input      domain.ShelfItemInput
		wantRating *int32
		wantNotes  *string
	}{
		{"nothing given keeps both", domain.ShelfItemInput{GameID: 100}, int32Ptr(8), stringPtr("first notes")},
		{"only notes given changes the notes", domain.ShelfItemInput{GameID: 100, Notes: stringPtr("second notes")}, int32Ptr(8), stringPtr("second notes")},
		{"only rating given changes the rating", domain.ShelfItemInput{GameID: 100, Rating: int32Ptr(9)}, int32Ptr(9), stringPtr("second notes")},
		{"rating 0 clears the rating", domain.ShelfItemInput{GameID: 100, Rating: int32Ptr(0)}, nil, stringPtr("second notes")},
		{"empty notes clear the notes", domain.ShelfItemInput{GameID: 100, Notes: stringPtr("")}, nil, nil},
		{"a rating can be set again after clearing", domain.ShelfItemInput{GameID: 100, Rating: int32Ptr(3), Notes: stringPtr("third notes")}, int32Ptr(3), stringPtr("third notes")},
	}

	// the steps build on each other: every one starts from the state left by the previous one
	for _, testCase := range tests {
		item, err := repo.AddToShelf(ctx, anna, domain.ShelfSectionOwned, &testCase.input)
		if err != nil {
			t.Fatalf("%s: AddToShelf: %v", testCase.name, err)
		}
		if !equalInt32Pointers(item.Rating, testCase.wantRating) || !equalStringPointers(item.Notes, testCase.wantNotes) {
			t.Errorf("%s: returned rating %v and notes %v, want rating %v and notes %v",
				testCase.name, describeInt32Pointer(item.Rating), describeStringPointer(item.Notes),
				describeInt32Pointer(testCase.wantRating), describeStringPointer(testCase.wantNotes))
		}
	}

	// re-adding never creates a second item for the same game
	items, total, err := repo.GetShelf(ctx, anna, nil)
	if err != nil {
		t.Fatalf("GetShelf: %v", err)
	}
	if total != 1 || len(items) != 1 {
		t.Fatalf("GetShelf returned %d items, total %d; want exactly one item", len(items), total)
	}
	if !equalInt32Pointers(items[0].Rating, int32Ptr(3)) || !equalStringPointers(items[0].Notes, stringPtr("third notes")) {
		t.Errorf("stored item = %+v, want rating 3 and notes \"third notes\"", items[0])
	}
}

func TestIntegration_AddToShelf_MovingToAnotherSectionSetsNewAddedAt(t *testing.T) {
	ctx := context.Background()
	pool := newTestPoolWithEmptyUsersTable(t)
	repo := NewPostgresRepository(pool)
	anna := addUserForShelfTest(t, repo, "Anna")
	longAgo := time.Date(2020, 1, 1, 12, 0, 0, 0, time.UTC)

	if _, err := repo.AddToShelf(ctx, anna, domain.ShelfSectionWishlist,
		&domain.ShelfItemInput{GameID: 100, Rating: int32Ptr(7)}); err != nil {
		t.Fatalf("AddToShelf: %v", err)
	}
	setShelfItemAddedAt(t, pool, anna.ID, 100, longAgo)

	// changing the rating inside the same section leaves added_at alone
	edited, err := repo.AddToShelf(ctx, anna, domain.ShelfSectionWishlist, &domain.ShelfItemInput{GameID: 100, Rating: int32Ptr(9)})
	if err != nil {
		t.Fatalf("edit in the same section: %v", err)
	}
	if !edited.AddedAt.Equal(longAgo) {
		t.Errorf("AddedAt after an edit in the same section = %v, want unchanged %v", edited.AddedAt, longAgo)
	}

	// wishlist -> owned: the game enters the shelf now; the rating is kept
	owned, err := repo.AddToShelf(ctx, anna, domain.ShelfSectionOwned, &domain.ShelfItemInput{GameID: 100})
	if err != nil {
		t.Fatalf("move to owned: %v", err)
	}
	if owned.Section != domain.ShelfSectionOwned || owned.Rating == nil || *owned.Rating != 9 {
		t.Errorf("after moving to owned: %+v, want section owned and rating 9 kept", owned)
	}
	if sinceMoved := time.Since(owned.AddedAt); sinceMoved < -clockSkewTolerance || sinceMoved > time.Minute {
		t.Errorf("AddedAt after moving to owned = %v, want the time of the move", owned.AddedAt)
	}

	// the other direction counts as a section change too
	setShelfItemAddedAt(t, pool, anna.ID, 100, longAgo)
	wishlisted, err := repo.AddToShelf(ctx, anna, domain.ShelfSectionWishlist, &domain.ShelfItemInput{GameID: 100})
	if err != nil {
		t.Fatalf("move back to wishlist: %v", err)
	}
	if sinceMoved := time.Since(wishlisted.AddedAt); sinceMoved < -clockSkewTolerance || sinceMoved > time.Minute {
		t.Errorf("AddedAt after moving to wishlist = %v, want the time of the move", wishlisted.AddedAt)
	}

	// the game is in one section only
	items, total, err := repo.GetShelf(ctx, anna, nil)
	if err != nil {
		t.Fatalf("GetShelf: %v", err)
	}
	if total != 1 || len(items) != 1 || items[0].Section != domain.ShelfSectionWishlist {
		t.Errorf("shelf = %+v (total %d), want one wishlist item", items, total)
	}
}

func TestIntegration_Shelves_AreIndependentPerUser(t *testing.T) {
	ctx := context.Background()
	repo := NewPostgresRepository(newTestPoolWithEmptyUsersTable(t))
	anna := addUserForShelfTest(t, repo, "Anna")
	bob := addUserForShelfTest(t, repo, "Bob")

	if _, err := repo.AddToShelf(ctx, anna, domain.ShelfSectionOwned, &domain.ShelfItemInput{GameID: 100, Rating: int32Ptr(9)}); err != nil {
		t.Fatalf("Anna AddToShelf: %v", err)
	}
	if _, err := repo.AddToShelf(ctx, bob, domain.ShelfSectionWishlist, &domain.ShelfItemInput{GameID: 100, Rating: int32Ptr(4)}); err != nil {
		t.Fatalf("Bob AddToShelf: %v", err)
	}

	for name, test := range map[string]struct {
		ref         domain.UserRef
		wantSection domain.ShelfSection
		wantRating  int32
	}{
		"Anna by id":      {anna, domain.ShelfSectionOwned, 9},
		"Bob by username": {domain.UserRef{Username: "bob"}, domain.ShelfSectionWishlist, 4},
	} {
		items, total, err := repo.GetShelf(ctx, test.ref, nil)
		if err != nil {
			t.Fatalf("%s: GetShelf: %v", name, err)
		}
		if total != 1 || len(items) != 1 || items[0].Section != test.wantSection || items[0].Rating == nil || *items[0].Rating != test.wantRating {
			t.Errorf("%s: shelf = %+v (total %d), want one %s item rated %d", name, items, total, test.wantSection, test.wantRating)
		}
	}
}

func TestIntegration_Shelf_MissingUser(t *testing.T) {
	ctx := context.Background()
	repo := NewPostgresRepository(newTestPoolWithEmptyUsersTable(t))

	for name, ref := range map[string]domain.UserRef{
		"by id":       {ID: 42},
		"by username": {Username: "nobody"},
	} {
		if _, err := repo.AddToShelf(ctx, ref, domain.ShelfSectionOwned, &domain.ShelfItemInput{GameID: 100}); !errors.Is(err, repository.ErrNotFound) {
			t.Errorf("AddToShelf %s: error = %v, want ErrNotFound", name, err)
		}
		if _, _, err := repo.GetShelf(ctx, ref, nil); !errors.Is(err, repository.ErrNotFound) {
			t.Errorf("GetShelf %s: error = %v, want ErrNotFound", name, err)
		}
	}
}

func TestIntegration_Shelf_ArchivedUserCanBeReadButNotChanged(t *testing.T) {
	ctx := context.Background()
	repo := NewPostgresRepository(newTestPoolWithEmptyUsersTable(t))
	anna := addUserForShelfTest(t, repo, "Anna")

	if _, err := repo.AddToShelf(ctx, anna, domain.ShelfSectionOwned, &domain.ShelfItemInput{GameID: 100, Rating: int32Ptr(8)}); err != nil {
		t.Fatalf("AddToShelf: %v", err)
	}
	if _, err := repo.ArchiveUser(ctx, anna); err != nil {
		t.Fatalf("ArchiveUser: %v", err)
	}

	for name, section := range map[string]domain.ShelfSection{"a new game": domain.ShelfSectionOwned, "moving a game": domain.ShelfSectionWishlist} {
		gameID := int64(200)
		if name == "moving a game" {
			gameID = 100
		}
		if _, err := repo.AddToShelf(ctx, anna, section, &domain.ShelfItemInput{GameID: gameID}); !errors.Is(err, repository.ErrUserArchived) {
			t.Errorf("AddToShelf (%s) for an archived user: error = %v, want ErrUserArchived", name, err)
		}
	}

	// the shelf is still readable and was not changed by the refused writes
	items, total, err := repo.GetShelf(ctx, anna, nil)
	if err != nil {
		t.Fatalf("GetShelf of an archived user: %v", err)
	}
	if total != 1 || len(items) != 1 || items[0].GameID != 100 || items[0].Section != domain.ShelfSectionOwned {
		t.Errorf("shelf = %+v (total %d), want the single owned game 100", items, total)
	}
}

func TestIntegration_RemoveFromShelf(t *testing.T) {
	ctx := context.Background()
	repo := NewPostgresRepository(newTestPoolWithEmptyUsersTable(t))
	anna := addUserForShelfTest(t, repo, "Anna")
	bob := addUserForShelfTest(t, repo, "Bob")

	for _, gameID := range []int64{100, 200} {
		if _, err := repo.AddToShelf(ctx, anna, domain.ShelfSectionOwned, &domain.ShelfItemInput{GameID: gameID}); err != nil {
			t.Fatalf("AddToShelf %d: %v", gameID, err)
		}
	}
	if _, err := repo.AddToShelf(ctx, bob, domain.ShelfSectionOwned, &domain.ShelfItemInput{GameID: 100}); err != nil {
		t.Fatalf("Bob AddToShelf: %v", err)
	}

	removed, err := repo.RemoveFromShelf(ctx, anna, 100)
	if err != nil || !removed {
		t.Fatalf("first RemoveFromShelf = %v, %v; want true", removed, err)
	}

	// idempotent: removing a game that is not on the shelf is not an error
	removed, err = repo.RemoveFromShelf(ctx, domain.UserRef{Username: "anna"}, 100)
	if err != nil || removed {
		t.Fatalf("second RemoveFromShelf = %v, %v; want false and no error", removed, err)
	}

	// only that game of that user is gone
	annaItems, _, err := repo.GetShelf(ctx, anna, nil)
	if err != nil {
		t.Fatalf("GetShelf Anna: %v", err)
	}
	if len(annaItems) != 1 || annaItems[0].GameID != 200 {
		t.Errorf("Anna's shelf = %+v, want only game 200", annaItems)
	}
	bobItems, _, err := repo.GetShelf(ctx, bob, nil)
	if err != nil {
		t.Fatalf("GetShelf Bob: %v", err)
	}
	if len(bobItems) != 1 || bobItems[0].GameID != 100 {
		t.Errorf("Bob's shelf = %+v, want his game 100 untouched", bobItems)
	}

	if _, err := repo.RemoveFromShelf(ctx, domain.UserRef{ID: 42}, 100); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("RemoveFromShelf of a missing user: error = %v, want ErrNotFound", err)
	}

	// an archived user's shelf is read-only
	if _, err := repo.ArchiveUser(ctx, anna); err != nil {
		t.Fatalf("ArchiveUser: %v", err)
	}
	if _, err := repo.RemoveFromShelf(ctx, anna, 200); !errors.Is(err, repository.ErrUserArchived) {
		t.Errorf("RemoveFromShelf for an archived user: error = %v, want ErrUserArchived", err)
	}
	if items, _, _ := repo.GetShelf(ctx, anna, nil); len(items) != 1 {
		t.Errorf("Anna's shelf = %+v, want game 200 still there", items)
	}
}

func TestIntegration_GetShelf_SectionOrderPagingAndTotal(t *testing.T) {
	ctx := context.Background()
	pool := newTestPoolWithEmptyUsersTable(t)
	repo := NewPostgresRepository(pool)
	anna := addUserForShelfTest(t, repo, "Anna")
	bob := addUserForShelfTest(t, repo, "Bob")
	insertFiveKnownShelfItems(t, pool, anna.ID)
	insertShelfItemWithFixedAddedAt(t, pool, bob.ID, 99, domain.ShelfSectionOwned, time.Now())

	tests := []struct {
		name      string
		ref       domain.UserRef
		filters   *repository.ShelfFilters
		want      []int64
		wantTotal int64
	}{
		{"nil filters: whole shelf, newest first, ties by game id", anna, nil, []int64{11, 12, 14, 10, 13}, 5},
		{"owned section only", anna, &repository.ShelfFilters{Section: domain.ShelfSectionOwned}, []int64{12, 14, 10}, 3},
		{"wishlist section only", anna, &repository.ShelfFilters{Section: domain.ShelfSectionWishlist}, []int64{11, 13}, 2},
		{"first page of the whole shelf", anna, &repository.ShelfFilters{Limit: 2}, []int64{11, 12}, 5},
		{"second page", anna, &repository.ShelfFilters{Limit: 2, Offset: 2}, []int64{14, 10}, 5},
		{"partial last page", anna, &repository.ShelfFilters{Limit: 2, Offset: 4}, []int64{13}, 5},
		{"offset past the end", anna, &repository.ShelfFilters{Limit: 2, Offset: 10}, []int64{}, 5},
		{"total counts the section, not the page", anna, &repository.ShelfFilters{Section: domain.ShelfSectionOwned, Limit: 2, Offset: 1}, []int64{14, 10}, 3},
		{"negative values mean the defaults", anna, &repository.ShelfFilters{Limit: -1, Offset: -3}, []int64{11, 12, 14, 10, 13}, 5},
		{"a user without items has an empty shelf", domain.UserRef{Username: "BOB"}, &repository.ShelfFilters{Section: domain.ShelfSectionWishlist}, []int64{}, 0},
		{"the shelf holds only the user's own items", bob, nil, []int64{99}, 1},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			items, total, err := repo.GetShelf(ctx, testCase.ref, testCase.filters)
			if err != nil {
				t.Fatalf("GetShelf: %v", err)
			}
			if got := extractGameIDs(items); !reflect.DeepEqual(got, testCase.want) {
				t.Errorf("game ids = %v, want %v", got, testCase.want)
			}
			if total != testCase.wantTotal {
				t.Errorf("total = %d, want %d", total, testCase.wantTotal)
			}
		})
	}
}

func TestIntegration_GetShelf_DefaultAndMaximumPageSize(t *testing.T) {
	ctx := context.Background()
	pool := newTestPoolWithEmptyUsersTable(t)
	repo := NewPostgresRepository(pool)
	anna := addUserForShelfTest(t, repo, "Anna")

	if _, err := pool.Exec(ctx,
		`insert into shelf_items (user_id, game_id, section) select $1, g, 'owned' from generate_series(1, 505) g`, anna.ID); err != nil {
		t.Fatalf("insert shelf items: %v", err)
	}

	items, total, err := repo.GetShelf(ctx, anna, &repository.ShelfFilters{})
	if err != nil {
		t.Fatalf("GetShelf: %v", err)
	}
	if len(items) != 50 || total != 505 {
		t.Errorf("default page: %d items, total %d; want 50 items, total 505", len(items), total)
	}

	items, total, err = repo.GetShelf(ctx, anna, &repository.ShelfFilters{Limit: 10000})
	if err != nil {
		t.Fatalf("GetShelf: %v", err)
	}
	if len(items) != 500 || total != 505 {
		t.Errorf("page above the maximum: %d items, total %d; want 500 items, total 505", len(items), total)
	}
}

func TestIntegration_GetUserWithShelf(t *testing.T) {
	ctx := context.Background()
	pool := newTestPoolWithEmptyUsersTable(t)
	repo := NewPostgresRepository(pool)
	anna := addUserForShelfTest(t, repo, "Anna")
	insertFiveKnownShelfItems(t, pool, anna.ID)

	user, items, shelfTotal, err := repo.GetUserWithShelf(ctx, domain.UserRef{Username: "ANNA"}, &repository.ShelfFilters{Limit: 2, Offset: 1})
	if err != nil {
		t.Fatalf("GetUserWithShelf: %v", err)
	}
	if user.ID != anna.ID || user.Username != "Anna" || !user.IsActive {
		t.Errorf("user = %+v, want the active user Anna (id %d)", user, anna.ID)
	}
	if got, want := extractGameIDs(items), []int64{12, 14}; !reflect.DeepEqual(got, want) {
		t.Errorf("shelf page = %v, want %v (second and third newest)", got, want)
	}
	if shelfTotal != 5 {
		t.Errorf("shelf total = %d, want 5 (the whole shelf, not the page)", shelfTotal)
	}

	// without filters: the first default page of the whole shelf
	_, items, shelfTotal, err = repo.GetUserWithShelf(ctx, anna, nil)
	if err != nil || len(items) != 5 || shelfTotal != 5 {
		t.Errorf("GetUserWithShelf without filters = %d items, total %d, err %v; want 5 items, total 5", len(items), shelfTotal, err)
	}

	// section filter applies to the page and to the total
	_, items, shelfTotal, err = repo.GetUserWithShelf(ctx, anna, &repository.ShelfFilters{Section: domain.ShelfSectionWishlist})
	if err != nil || !reflect.DeepEqual(extractGameIDs(items), []int64{11, 13}) || shelfTotal != 2 {
		t.Errorf("wishlist page = %v, total %d, err %v; want [11 13], total 2", extractGameIDs(items), shelfTotal, err)
	}

	// an archived user can still be read, together with the shelf
	if _, err := repo.ArchiveUser(ctx, anna); err != nil {
		t.Fatalf("ArchiveUser: %v", err)
	}
	user, items, _, err = repo.GetUserWithShelf(ctx, anna, nil)
	if err != nil || user.IsActive || len(items) != 5 {
		t.Errorf("archived user: %+v, %d items, err %v; want inactive user with the shelf", user, len(items), err)
	}

	if _, _, _, err := repo.GetUserWithShelf(ctx, domain.UserRef{ID: 42}, nil); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("missing user: error = %v, want ErrNotFound", err)
	}
}

// An archived user's shelf is read-only, but archiving is not final: UpdateUser with
// is_active=true restores the user, and the shelf (kept while archived) can be changed again.
func TestIntegration_Shelf_ARestoredUserCanChangeTheShelfAgain(t *testing.T) {
	ctx := context.Background()
	repo := NewPostgresRepository(newTestPoolWithEmptyUsersTable(t))
	anna := addUserForShelfTest(t, repo, "Anna")

	if _, err := repo.AddToShelf(ctx, anna, domain.ShelfSectionOwned, &domain.ShelfItemInput{GameID: 100}); err != nil {
		t.Fatalf("AddToShelf: %v", err)
	}
	if _, err := repo.ArchiveUser(ctx, anna); err != nil {
		t.Fatalf("ArchiveUser: %v", err)
	}
	if _, err := repo.RemoveFromShelf(ctx, anna, 100); !errors.Is(err, repository.ErrUserArchived) {
		t.Fatalf("RemoveFromShelf for an archived user: error = %v, want ErrUserArchived", err)
	}

	if _, err := repo.UpdateUser(ctx, anna, &domain.UserUpdate{IsActive: boolPtr(true)}); err != nil {
		t.Fatalf("restoring the user: %v", err)
	}

	removed, err := repo.RemoveFromShelf(ctx, anna, 100)
	if err != nil || !removed {
		t.Errorf("RemoveFromShelf after the restore = %v, %v; want true, nil (the shelf was kept)", removed, err)
	}
}
