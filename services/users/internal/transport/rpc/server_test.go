package rpc

import (
	"context"
	"reflect"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/paciorek-lukasz/board-game-picker/proto/users"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
)

// fakeUserService records the last arguments it received and answers with the configured
// results; with failure set, every call fails with it.
type fakeUserService struct {
	failure error

	callCount int

	receivedGetUsers   *domain.GetUsersRequest
	receivedGetUser    *domain.GetUserRequest
	receivedNewUser    *domain.NewUser
	receivedRef        domain.UserRef
	receivedUpdate     *domain.UserUpdate
	receivedGetShelf   *domain.GetShelfRequest
	receivedSection    domain.ShelfSection
	receivedShelfInput *domain.ShelfItemInput
	receivedGameID     int64

	users      []*domain.User
	user       *domain.User
	shelf      []*domain.ShelfItem
	shelfTotal int64
	shelfItem  *domain.ShelfItem
	changed    bool
}

func (fake *fakeUserService) GetUsers(_ context.Context, request *domain.GetUsersRequest) (*domain.GetUsersResponse, error) {
	fake.callCount++
	fake.receivedGetUsers = request
	if fake.failure != nil {
		return nil, fake.failure
	}
	return &domain.GetUsersResponse{Users: fake.users, Total: 42}, nil
}

func (fake *fakeUserService) GetUser(_ context.Context, request *domain.GetUserRequest) (*domain.GetUserResponse, error) {
	fake.callCount++
	fake.receivedGetUser = request
	if fake.failure != nil {
		return nil, fake.failure
	}
	return &domain.GetUserResponse{User: fake.user, Shelf: fake.shelf, ShelfTotal: fake.shelfTotal}, nil
}

func (fake *fakeUserService) AddUser(_ context.Context, newUser *domain.NewUser) (*domain.User, error) {
	fake.callCount++
	fake.receivedNewUser = newUser
	return fake.user, fake.failure
}

func (fake *fakeUserService) UpdateUser(_ context.Context, ref domain.UserRef, userUpdate *domain.UserUpdate) (*domain.User, error) {
	fake.callCount++
	fake.receivedRef, fake.receivedUpdate = ref, userUpdate
	return fake.user, fake.failure
}

func (fake *fakeUserService) DeleteUser(_ context.Context, ref domain.UserRef) (bool, error) {
	fake.callCount++
	fake.receivedRef = ref
	return fake.changed, fake.failure
}

func (fake *fakeUserService) GetShelf(_ context.Context, request *domain.GetShelfRequest) (*domain.GetShelfResponse, error) {
	fake.callCount++
	fake.receivedGetShelf = request
	if fake.failure != nil {
		return nil, fake.failure
	}
	return &domain.GetShelfResponse{Items: fake.shelf, Total: fake.shelfTotal}, nil
}

func (fake *fakeUserService) AddToShelf(_ context.Context, ref domain.UserRef, section domain.ShelfSection, input *domain.ShelfItemInput) (*domain.ShelfItem, error) {
	fake.callCount++
	fake.receivedRef, fake.receivedSection, fake.receivedShelfInput = ref, section, input
	return fake.shelfItem, fake.failure
}

func (fake *fakeUserService) RemoveFromShelf(_ context.Context, ref domain.UserRef, gameID int64) (bool, error) {
	fake.callCount++
	fake.receivedRef, fake.receivedGameID = ref, gameID
	return fake.changed, fake.failure
}

func TestGrpcServer_PassesServiceStatusToClient(t *testing.T) {
	ctx := context.Background()
	selectorByID := &pb.GetUserRequest_Id{Id: 1}

	calls := map[string]func(server *GrpcServer) error{
		"GetUsers": func(server *GrpcServer) error { _, err := server.GetUsers(ctx, &pb.GetUsersRequest{}); return err },
		"GetUser": func(server *GrpcServer) error {
			_, err := server.GetUser(ctx, &pb.GetUserRequest{Selector: selectorByID})
			return err
		},
		"AddUser": func(server *GrpcServer) error {
			_, err := server.AddUser(ctx, &pb.AddUserRequest{Username: "anna"})
			return err
		},
		"UpdateUser": func(server *GrpcServer) error {
			_, err := server.UpdateUser(ctx, &pb.UpdateUserRequest{Selector: &pb.UpdateUserRequest_Id{Id: 1}})
			return err
		},
		"DeleteUser": func(server *GrpcServer) error {
			_, err := server.DeleteUser(ctx, &pb.DeleteUserRequest{Selector: &pb.DeleteUserRequest_Id{Id: 1}})
			return err
		},
		"GetShelf": func(server *GrpcServer) error {
			_, err := server.GetShelf(ctx, &pb.GetShelfRequest{Selector: &pb.GetShelfRequest_Id{Id: 1}})
			return err
		},
		"AddToShelf": func(server *GrpcServer) error {
			_, err := server.AddToShelf(ctx, &pb.AddToShelfRequest{
				Selector: &pb.AddToShelfRequest_Id{Id: 1}, Section: pb.ShelfSection_SHELF_SECTION_OWNED, Item: &pb.ShelfItemRequest{GameId: 5},
			})
			return err
		},
		"RemoveFromShelf": func(server *GrpcServer) error {
			_, err := server.RemoveFromShelf(ctx, &pb.RemoveFromShelfRequest{Selector: &pb.RemoveFromShelfRequest_Id{Id: 1}, GameId: 5})
			return err
		},
	}

	statuses := []codes.Code{
		codes.InvalidArgument, codes.NotFound, codes.AlreadyExists, codes.FailedPrecondition,
		codes.DeadlineExceeded, codes.Canceled, codes.Unavailable, codes.Internal,
	}

	for method, call := range calls {
		for _, code := range statuses {
			t.Run(method+"/"+code.String(), func(t *testing.T) {
				server := NewGrpcServer(&fakeUserService{failure: status.Error(code, "boom")})

				if got := status.Code(call(server)); got != code {
					t.Errorf("code = %v, want %v", got, code)
				}
			})
		}
	}
}

func TestGrpcServer_RejectsUnknownEnumValuesWithoutCallingTheService(t *testing.T) {
	ctx := context.Background()
	fake := &fakeUserService{}
	server := NewGrpcServer(fake)

	calls := map[string]func() error{
		"GetUsers with unknown sort_by": func() error {
			_, err := server.GetUsers(ctx, &pb.GetUsersRequest{SortBy: pb.UserSortBy(99)})
			return err
		},
		"GetShelf with unknown section": func() error {
			_, err := server.GetShelf(ctx, &pb.GetShelfRequest{Selector: &pb.GetShelfRequest_Id{Id: 1}, Section: pb.ShelfSection(99)})
			return err
		},
		"AddToShelf with unknown section": func() error {
			_, err := server.AddToShelf(ctx, &pb.AddToShelfRequest{
				Selector: &pb.AddToShelfRequest_Id{Id: 1}, Section: pb.ShelfSection(99), Item: &pb.ShelfItemRequest{GameId: 5},
			})
			return err
		},
	}

	for name, call := range calls {
		if got := status.Code(call()); got != codes.InvalidArgument {
			t.Errorf("%s: code = %v, want InvalidArgument", name, got)
		}
	}
	if fake.callCount != 0 {
		t.Errorf("the service was called %d times, want 0", fake.callCount)
	}
}

func TestGrpcServer_GetUsers_MapsTheRequestAndTheResponse(t *testing.T) {
	fake := &fakeUserService{users: []*domain.User{{ID: 1, Username: "anna", JoinedAt: joinedAt, IsActive: true}}}

	response, err := NewGrpcServer(fake).GetUsers(context.Background(), &pb.GetUsersRequest{
		UsernameContains: "an", IsActive: boolPtr(true), Limit: 5,
	})
	if err != nil {
		t.Fatalf("GetUsers: %v", err)
	}

	want := &domain.GetUsersRequest{UsernameContains: "an", IsActive: boolPtr(true), Limit: 5}
	if !reflect.DeepEqual(fake.receivedGetUsers, want) {
		t.Errorf("service received %+v, want %+v", fake.receivedGetUsers, want)
	}
	if response.GetTotal() != 42 || len(response.GetUsers()) != 1 || response.GetUsers()[0].GetUsername() != "anna" {
		t.Errorf("response = %v, want total 42 and the user anna", response)
	}
}

func TestGrpcServer_GetUser_PassesTheShelfPagingAndReturnsTheShelf(t *testing.T) {
	fake := &fakeUserService{
		user:       &domain.User{ID: 1, Username: "anna", JoinedAt: joinedAt},
		shelf:      []*domain.ShelfItem{{GameID: 11, Section: domain.ShelfSectionOwned, AddedAt: addedAt}},
		shelfTotal: 90,
	}

	response, err := NewGrpcServer(fake).GetUser(context.Background(), &pb.GetUserRequest{
		Selector: &pb.GetUserRequest_Username{Username: "Anna"}, IncludeShelf: true, ShelfLimit: 10, ShelfOffset: 20,
	})
	if err != nil {
		t.Fatalf("GetUser: %v", err)
	}

	want := &domain.GetUserRequest{Ref: domain.UserRef{Username: "Anna"}, IncludeShelf: true, ShelfLimit: 10, ShelfOffset: 20}
	if !reflect.DeepEqual(fake.receivedGetUser, want) {
		t.Errorf("service received %+v, want %+v", fake.receivedGetUser, want)
	}
	if response.GetShelfTotal() != 90 || len(response.GetUser().GetShelf()) != 1 {
		t.Errorf("response = %v, want one shelf item embedded in the user and shelf_total 90", response)
	}
}

func TestGrpcServer_AddUser_ReturnsTheStoredUser(t *testing.T) {
	fake := &fakeUserService{user: &domain.User{ID: 3, Username: "anna", JoinedAt: joinedAt, IsActive: true}}

	response, err := NewGrpcServer(fake).AddUser(context.Background(), &pb.AddUserRequest{Username: "anna", DisplayName: "Anna"})
	if err != nil {
		t.Fatalf("AddUser: %v", err)
	}

	if *fake.receivedNewUser != (domain.NewUser{Username: "anna", DisplayName: "Anna"}) {
		t.Errorf("service received %+v, want the fields of the request", fake.receivedNewUser)
	}
	if response.GetUser().GetId() != 3 {
		t.Errorf("response = %v, want user 3", response)
	}
}

func TestGrpcServer_UpdateUser_KeepsUnsetFieldsNil(t *testing.T) {
	fake := &fakeUserService{user: &domain.User{ID: 3, JoinedAt: joinedAt}}

	_, err := NewGrpcServer(fake).UpdateUser(context.Background(), &pb.UpdateUserRequest{
		Selector: &pb.UpdateUserRequest_Username{Username: "anna"}, Bio: stringPtr(""),
	})
	if err != nil {
		t.Fatalf("UpdateUser: %v", err)
	}

	if fake.receivedRef != (domain.UserRef{Username: "anna"}) || !reflect.DeepEqual(fake.receivedUpdate, &domain.UserUpdate{Bio: stringPtr("")}) {
		t.Errorf("service received %+v and %+v, want the username and only the bio set", fake.receivedRef, fake.receivedUpdate)
	}
}

func TestGrpcServer_DeleteUserAndRemoveFromShelf_ReportWhetherAnythingChanged(t *testing.T) {
	for _, changed := range []bool{true, false} {
		fake := &fakeUserService{changed: changed}
		server := NewGrpcServer(fake)

		deleted, err := server.DeleteUser(context.Background(), &pb.DeleteUserRequest{Selector: &pb.DeleteUserRequest_Id{Id: 4}})
		if err != nil || deleted.GetDeleted() != changed || fake.receivedRef != (domain.UserRef{ID: 4}) {
			t.Errorf("DeleteUser (changed %v) = %v, %v; service saw %+v", changed, deleted, err, fake.receivedRef)
		}

		removed, err := server.RemoveFromShelf(context.Background(), &pb.RemoveFromShelfRequest{Selector: &pb.RemoveFromShelfRequest_Id{Id: 4}, GameId: 9})
		if err != nil || removed.GetRemoved() != changed || fake.receivedGameID != 9 {
			t.Errorf("RemoveFromShelf (changed %v) = %v, %v; service saw game %d", changed, removed, err, fake.receivedGameID)
		}
	}
}

func TestGrpcServer_GetShelf_PassesSectionAndPaging(t *testing.T) {
	fake := &fakeUserService{
		shelf:      []*domain.ShelfItem{{GameID: 11, Section: domain.ShelfSectionWishlist, AddedAt: addedAt}},
		shelfTotal: 30,
	}

	response, err := NewGrpcServer(fake).GetShelf(context.Background(), &pb.GetShelfRequest{
		Selector: &pb.GetShelfRequest_Id{Id: 1}, Section: pb.ShelfSection_SHELF_SECTION_WISHLIST, Limit: 2, Offset: 4,
	})
	if err != nil {
		t.Fatalf("GetShelf: %v", err)
	}

	want := &domain.GetShelfRequest{Ref: domain.UserRef{ID: 1}, Section: domain.ShelfSectionWishlist, Limit: 2, Offset: 4}
	if !reflect.DeepEqual(fake.receivedGetShelf, want) || response.GetTotal() != 30 || len(response.GetItems()) != 1 {
		t.Errorf("service received %+v, response %v; want %+v and one item, total 30", fake.receivedGetShelf, response, want)
	}
}

func TestGrpcServer_AddToShelf_PassesSectionAndItemAndReturnsTheStoredItem(t *testing.T) {
	fake := &fakeUserService{shelfItem: &domain.ShelfItem{GameID: 5, Section: domain.ShelfSectionOwned, AddedAt: addedAt}}

	response, err := NewGrpcServer(fake).AddToShelf(context.Background(), &pb.AddToShelfRequest{
		Selector: &pb.AddToShelfRequest_Username{Username: "anna"}, Section: pb.ShelfSection_SHELF_SECTION_OWNED,
		Item: &pb.ShelfItemRequest{GameId: 5, Rating: int32Ptr(0)},
	})
	if err != nil {
		t.Fatalf("AddToShelf: %v", err)
	}

	wantInput := &domain.ShelfItemInput{GameID: 5, Rating: int32Ptr(0)}
	if fake.receivedRef != (domain.UserRef{Username: "anna"}) || fake.receivedSection != domain.ShelfSectionOwned ||
		!reflect.DeepEqual(fake.receivedShelfInput, wantInput) {
		t.Errorf("service received %+v, %q, %+v; want anna, owned and %+v", fake.receivedRef, fake.receivedSection, fake.receivedShelfInput, wantInput)
	}
	if response.GetItem().GetGameId() != 5 || response.GetItem().GetSection() != pb.ShelfSection_SHELF_SECTION_OWNED {
		t.Errorf("response = %v, want game 5 in the owned section", response)
	}
}
