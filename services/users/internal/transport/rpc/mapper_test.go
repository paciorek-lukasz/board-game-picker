package rpc

import (
	"reflect"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/paciorek-lukasz/board-game-picker/proto/users"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
)

func int32Ptr(value int32) *int32    { return &value }
func stringPtr(value string) *string { return &value }
func boolPtr(value bool) *bool       { return &value }

func TestMapSelectorToDomainUserRef(t *testing.T) {
	tests := []struct {
		name     string
		id       int64
		username string
		want     domain.UserRef
	}{
		{"by id", 7, "", domain.UserRef{ID: 7}},
		{"by username", 0, "Anna", domain.UserRef{Username: "Anna"}},
		{"nothing selected", 0, "", domain.UserRef{}},
		// the proto oneof allows only one of them; a message built by hand with both keeps the id
		{"id wins over username", 7, "Anna", domain.UserRef{ID: 7}},
		// the username is passed exactly as given: the service decides what is valid
		{"username with spaces is not trimmed", 0, " Anna ", domain.UserRef{Username: " Anna "}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := mapSelectorToDomainUserRef(testCase.id, testCase.username)

			if got != testCase.want {
				t.Errorf("got %+v, want %+v", got, testCase.want)
			}
		})
	}
}

func TestMapProtoSectionToDomain(t *testing.T) {
	tests := []struct {
		section pb.ShelfSection
		want    domain.ShelfSection
	}{
		{pb.ShelfSection_SHELF_SECTION_UNSPECIFIED, ""},
		{pb.ShelfSection_SHELF_SECTION_OWNED, domain.ShelfSectionOwned},
		{pb.ShelfSection_SHELF_SECTION_WISHLIST, domain.ShelfSectionWishlist},
	}

	for _, testCase := range tests {
		got, err := mapProtoSectionToDomain(testCase.section)
		if err != nil {
			t.Errorf("%v: unexpected error %v", testCase.section, err)
		}
		if got != testCase.want {
			t.Errorf("%v: got %q, want %q", testCase.section, got, testCase.want)
		}
	}
}

func TestMapProtoSectionToDomain_RejectsAnUnknownValue(t *testing.T) {
	_, err := mapProtoSectionToDomain(pb.ShelfSection(99))

	if got := status.Code(err); got != codes.InvalidArgument {
		t.Errorf("code = %v, want InvalidArgument (err=%v)", got, err)
	}
}

var (
	joinedAt = time.Date(2026, 3, 4, 10, 30, 0, 0, time.FixedZone("CET", 3600))
	addedAt  = time.Date(2026, 5, 6, 7, 8, 9, 123000000, time.UTC)
)

func TestMapDomainUserToProto(t *testing.T) {
	user := &domain.User{
		ID: 7, Username: "Anna", DisplayName: "Anna K.", Bio: "bio", Country: "Poland", JoinedAt: joinedAt, IsActive: true,
	}

	got := mapDomainUserToProto(user, nil)

	want := &pb.User{
		Id: 7, Username: "Anna", DisplayName: "Anna K.", Bio: "bio", Country: "Poland",
		JoinedAt: "2026-03-04T09:30:00Z", // always UTC
		IsActive: true,
	}
	if !reflect.DeepEqual(got.String(), want.String()) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestMapDomainUserToProto_ArchivedUserWithAShelfPage(t *testing.T) {
	user := &domain.User{ID: 7, Username: "Anna", JoinedAt: joinedAt, IsActive: false}
	shelf := []*domain.ShelfItem{
		{GameID: 11, Section: domain.ShelfSectionOwned, Rating: int32Ptr(8), AddedAt: addedAt, Notes: stringPtr("great")},
		{GameID: 12, Section: domain.ShelfSectionWishlist, AddedAt: addedAt},
	}

	got := mapDomainUserToProto(user, shelf)

	if got.GetIsActive() {
		t.Errorf("is_active = true, want false for an archived user")
	}
	if len(got.GetShelf()) != 2 {
		t.Fatalf("shelf has %d items, want 2", len(got.GetShelf()))
	}
	first, second := got.GetShelf()[0], got.GetShelf()[1]
	if first.GetGameId() != 11 || first.GetSection() != pb.ShelfSection_SHELF_SECTION_OWNED ||
		first.GetRating() != 8 || first.GetNotes() != "great" || first.GetAddedAt() != "2026-05-06T07:08:09.123Z" {
		t.Errorf("first item = %v, want game 11, owned, rating 8, notes, added_at in UTC", first)
	}
	// unset optional fields must stay unset, not become 0 or ""
	if second.Rating != nil || second.Notes != nil || second.GetSection() != pb.ShelfSection_SHELF_SECTION_WISHLIST {
		t.Errorf("second item = %v, want a wishlist item with rating and notes unset", second)
	}
}

func TestMapProtoGetUsersRequestToDomain(t *testing.T) {
	got, err := mapProtoGetUsersRequestToDomain(&pb.GetUsersRequest{
		UsernameContains: " ann ", Countries: []string{"Poland", ""}, IsActive: boolPtr(false),
		Limit: 10, Offset: 20,
		SortBy: pb.UserSortBy_USER_SORT_BY_JOINED_AT, SortOrder: pb.UserSortOrder_USER_SORT_ORDER_DESC,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := &domain.GetUsersRequest{
		UsernameContains: " ann ", Countries: []string{"Poland", ""}, IsActive: boolPtr(false),
		Limit: 10, Offset: 20, SortBy: domain.UserSortByJoinedAt, SortOrder: domain.SortOrderDesc,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestMapProtoGetUsersRequestToDomain_UnsetIsActiveMeansAllUsers(t *testing.T) {
	got, err := mapProtoGetUsersRequestToDomain(&pb.GetUsersRequest{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got.IsActive != nil {
		t.Errorf("IsActive = %v, want nil (all users)", *got.IsActive)
	}
}

func TestMapProtoGetUsersRequestToDomain_RejectsUnknownSortValues(t *testing.T) {
	for name, request := range map[string]*pb.GetUsersRequest{
		"sort by":    {SortBy: pb.UserSortBy(99)},
		"sort order": {SortOrder: pb.UserSortOrder(99)},
	} {
		_, err := mapProtoGetUsersRequestToDomain(request)

		if got := status.Code(err); got != codes.InvalidArgument {
			t.Errorf("%s: code = %v, want InvalidArgument (err=%v)", name, got, err)
		}
	}
}

func TestMapProtoUserUpdateToDomain_UnsetFieldsStayNil(t *testing.T) {
	got := mapProtoUpdateUserRequestToDomainUpdate(&pb.UpdateUserRequest{
		Bio: stringPtr(""), IsActive: boolPtr(true),
	})

	want := &domain.UserUpdate{Bio: stringPtr(""), IsActive: boolPtr(true)}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v (an empty string is a value, an unset field is nil)", got, want)
	}
}

func TestMapProtoShelfItemRequestToDomain(t *testing.T) {
	tests := []struct {
		name string
		item *pb.ShelfItemRequest
		want *domain.ShelfItemInput
	}{
		{"nothing but the game", &pb.ShelfItemRequest{GameId: 5}, &domain.ShelfItemInput{GameID: 5}},
		{"zero rating and empty notes are values that clear", &pb.ShelfItemRequest{GameId: 5, Rating: int32Ptr(0), Notes: stringPtr("")},
			&domain.ShelfItemInput{GameID: 5, Rating: int32Ptr(0), Notes: stringPtr("")}},
		{"everything", &pb.ShelfItemRequest{GameId: 5, Rating: int32Ptr(9), Notes: stringPtr("n")},
			&domain.ShelfItemInput{GameID: 5, Rating: int32Ptr(9), Notes: stringPtr("n")}},
		{"no item at all", nil, nil},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := mapProtoShelfItemRequestToDomain(testCase.item)

			if !reflect.DeepEqual(got, testCase.want) {
				t.Errorf("got %+v, want %+v", got, testCase.want)
			}
		})
	}
}

func TestMapDomainGetUserResponseToProto(t *testing.T) {
	response := &domain.GetUserResponse{
		User:       &domain.User{ID: 7, Username: "Anna", JoinedAt: joinedAt, IsActive: true},
		Shelf:      []*domain.ShelfItem{{GameID: 11, Section: domain.ShelfSectionOwned, AddedAt: addedAt}},
		ShelfTotal: 120,
	}

	got := mapDomainGetUserResponseToProto(response)

	if got.GetUser().GetId() != 7 || len(got.GetUser().GetShelf()) != 1 || got.GetShelfTotal() != 120 {
		t.Errorf("got %v, want user 7 with one shelf item and shelf_total 120", got)
	}
}

func TestMapDomainGetShelfResponseToProto(t *testing.T) {
	got := mapDomainGetShelfResponseToProto(&domain.GetShelfResponse{
		Items: []*domain.ShelfItem{{GameID: 11, Section: domain.ShelfSectionWishlist, AddedAt: addedAt}},
		Total: 30,
	})

	if len(got.GetItems()) != 1 || got.GetTotal() != 30 || got.GetItems()[0].GetSection() != pb.ShelfSection_SHELF_SECTION_WISHLIST {
		t.Errorf("got %v, want one wishlist item and total 30", got)
	}
}
