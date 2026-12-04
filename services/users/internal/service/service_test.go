package service

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/repository"
)

// fakeRepository is a hand-written test double for repository.Repository. Each method counts
// the call, records its arguments and delegates to the matching func field (a test sets only
// the ones it expects to be called).
type fakeRepository struct {
	addUserFunc          func(ctx context.Context, newUser *domain.NewUser) (*domain.User, error)
	getUserFunc          func(ctx context.Context, ref domain.UserRef) (*domain.User, error)
	getUsersFunc         func(ctx context.Context, filters *repository.UserFilters) ([]*domain.User, int64, error)
	updateUserFunc       func(ctx context.Context, ref domain.UserRef, userUpdate *domain.UserUpdate) (*domain.User, error)
	archiveUserFunc      func(ctx context.Context, ref domain.UserRef) (bool, error)
	addToShelfFunc       func(ctx context.Context, ref domain.UserRef, section domain.ShelfSection, input *domain.ShelfItemInput) (*domain.ShelfItem, error)
	removeFromShelfFunc  func(ctx context.Context, ref domain.UserRef, gameID int64) (bool, error)
	getShelfFunc         func(ctx context.Context, ref domain.UserRef, filters *repository.ShelfFilters) ([]*domain.ShelfItem, int64, error)
	getUserWithShelfFunc func(ctx context.Context, ref domain.UserRef, filters *repository.ShelfFilters) (*domain.User, []*domain.ShelfItem, int64, error)

	callCounts map[string]int

	receivedNewUser      *domain.NewUser
	receivedRef          domain.UserRef
	receivedUserUpdate   *domain.UserUpdate
	receivedUserFilters  *repository.UserFilters
	receivedShelfFilters *repository.ShelfFilters
	receivedSection      domain.ShelfSection
	receivedShelfInput   *domain.ShelfItemInput
	receivedGameID       int64
}

var _ repository.Repository = (*fakeRepository)(nil)

func (fake *fakeRepository) countCall(methodName string) {
	if fake.callCounts == nil {
		fake.callCounts = map[string]int{}
	}
	fake.callCounts[methodName]++
}

func (fake *fakeRepository) AddUser(ctx context.Context, newUser *domain.NewUser) (*domain.User, error) {
	fake.countCall("AddUser")
	fake.receivedNewUser = newUser
	return fake.addUserFunc(ctx, newUser)
}

func (fake *fakeRepository) GetUser(ctx context.Context, ref domain.UserRef) (*domain.User, error) {
	fake.countCall("GetUser")
	fake.receivedRef = ref
	return fake.getUserFunc(ctx, ref)
}

func (fake *fakeRepository) GetUsers(ctx context.Context, filters *repository.UserFilters) ([]*domain.User, int64, error) {
	fake.countCall("GetUsers")
	fake.receivedUserFilters = filters
	return fake.getUsersFunc(ctx, filters)
}

func (fake *fakeRepository) UpdateUser(ctx context.Context, ref domain.UserRef, userUpdate *domain.UserUpdate) (*domain.User, error) {
	fake.countCall("UpdateUser")
	fake.receivedRef = ref
	fake.receivedUserUpdate = userUpdate
	return fake.updateUserFunc(ctx, ref, userUpdate)
}

func (fake *fakeRepository) ArchiveUser(ctx context.Context, ref domain.UserRef) (bool, error) {
	fake.countCall("ArchiveUser")
	fake.receivedRef = ref
	return fake.archiveUserFunc(ctx, ref)
}

func (fake *fakeRepository) AddToShelf(ctx context.Context, ref domain.UserRef, section domain.ShelfSection, input *domain.ShelfItemInput) (*domain.ShelfItem, error) {
	fake.countCall("AddToShelf")
	fake.receivedRef = ref
	fake.receivedSection = section
	fake.receivedShelfInput = input
	return fake.addToShelfFunc(ctx, ref, section, input)
}

func (fake *fakeRepository) RemoveFromShelf(ctx context.Context, ref domain.UserRef, gameID int64) (bool, error) {
	fake.countCall("RemoveFromShelf")
	fake.receivedRef = ref
	fake.receivedGameID = gameID
	return fake.removeFromShelfFunc(ctx, ref, gameID)
}

func (fake *fakeRepository) GetShelf(ctx context.Context, ref domain.UserRef, filters *repository.ShelfFilters) ([]*domain.ShelfItem, int64, error) {
	fake.countCall("GetShelf")
	fake.receivedRef = ref
	fake.receivedShelfFilters = filters
	return fake.getShelfFunc(ctx, ref, filters)
}

func (fake *fakeRepository) GetUserWithShelf(ctx context.Context, ref domain.UserRef, filters *repository.ShelfFilters) (*domain.User, []*domain.ShelfItem, int64, error) {
	fake.countCall("GetUserWithShelf")
	fake.receivedRef = ref
	fake.receivedShelfFilters = filters
	return fake.getUserWithShelfFunc(ctx, ref, filters)
}

// fakeGameChecker is a test double for GameChecker; without gameExistsFunc every game exists.
type fakeGameChecker struct {
	gameExistsFunc  func(ctx context.Context, gameID int64) (bool, error)
	receivedGameIDs []int64
}

var _ GameChecker = (*fakeGameChecker)(nil)

func (fake *fakeGameChecker) GameExists(ctx context.Context, gameID int64) (bool, error) {
	fake.receivedGameIDs = append(fake.receivedGameIDs, gameID)
	if fake.gameExistsFunc == nil {
		return true, nil
	}
	return fake.gameExistsFunc(ctx, gameID)
}

// newTestService builds a service in which every game exists in the catalog.
func newTestService(userRepository repository.Repository) *Service {
	return New(userRepository, &fakeGameChecker{})
}

func codeOf(err error) codes.Code { return status.Code(err) }

func stringPtr(value string) *string { return &value }

func boolPtr(value bool) *bool { return &value }

func int32Ptr(value int32) *int32 { return &value }
