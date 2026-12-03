package rpc

import (
	"fmt"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/paciorek-lukasz/board-game-picker/proto/users"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
)

// mapSelectorToDomainUserRef turns the id/username oneof of a request into a user reference.
// The username is passed exactly as given: the service decides what is valid.
func mapSelectorToDomainUserRef(id int64, username string) domain.UserRef {
	if id != 0 {
		return domain.UserRef{ID: id}
	}
	return domain.UserRef{Username: username}
}

func mapProtoSectionToDomain(section pb.ShelfSection) (domain.ShelfSection, error) {
	switch section {
	case pb.ShelfSection_SHELF_SECTION_UNSPECIFIED:
		return "", nil
	case pb.ShelfSection_SHELF_SECTION_OWNED:
		return domain.ShelfSectionOwned, nil
	case pb.ShelfSection_SHELF_SECTION_WISHLIST:
		return domain.ShelfSectionWishlist, nil
	default:
		return "", status.Error(codes.InvalidArgument, fmt.Sprintf("unknown shelf section %d", int32(section)))
	}
}

func mapDomainSectionToProto(section domain.ShelfSection) pb.ShelfSection {
	switch section {
	case domain.ShelfSectionOwned:
		return pb.ShelfSection_SHELF_SECTION_OWNED
	case domain.ShelfSectionWishlist:
		return pb.ShelfSection_SHELF_SECTION_WISHLIST
	default:
		return pb.ShelfSection_SHELF_SECTION_UNSPECIFIED
	}
}

func mapProtoSortByToDomain(sortBy pb.UserSortBy) (domain.UserSortBy, error) {
	switch sortBy {
	case pb.UserSortBy_USER_SORT_BY_UNSPECIFIED:
		return domain.UserSortByUnspecified, nil
	case pb.UserSortBy_USER_SORT_BY_USERNAME:
		return domain.UserSortByUsername, nil
	case pb.UserSortBy_USER_SORT_BY_JOINED_AT:
		return domain.UserSortByJoinedAt, nil
	default:
		return 0, status.Error(codes.InvalidArgument, fmt.Sprintf("unknown sort_by %d", int32(sortBy)))
	}
}

func mapProtoSortOrderToDomain(sortOrder pb.UserSortOrder) (domain.SortOrder, error) {
	switch sortOrder {
	case pb.UserSortOrder_USER_SORT_ORDER_UNSPECIFIED:
		return domain.SortOrderUnspecified, nil
	case pb.UserSortOrder_USER_SORT_ORDER_ASC:
		return domain.SortOrderAsc, nil
	case pb.UserSortOrder_USER_SORT_ORDER_DESC:
		return domain.SortOrderDesc, nil
	default:
		return 0, status.Error(codes.InvalidArgument, fmt.Sprintf("unknown sort_order %d", int32(sortOrder)))
	}
}

func mapProtoGetUsersRequestToDomain(request *pb.GetUsersRequest) (*domain.GetUsersRequest, error) {
	sortBy, err := mapProtoSortByToDomain(request.GetSortBy())
	if err != nil {
		return nil, err
	}
	sortOrder, err := mapProtoSortOrderToDomain(request.GetSortOrder())
	if err != nil {
		return nil, err
	}

	return &domain.GetUsersRequest{
		UsernameContains: request.GetUsernameContains(),
		Countries:        request.GetCountries(),
		IsActive:         request.IsActive,
		Limit:            request.GetLimit(),
		Offset:           request.GetOffset(),
		SortBy:           sortBy,
		SortOrder:        sortOrder,
	}, nil
}

func mapProtoAddUserRequestToDomain(request *pb.AddUserRequest) *domain.NewUser {
	return &domain.NewUser{
		Username:    request.GetUsername(),
		DisplayName: request.GetDisplayName(),
		Bio:         request.GetBio(),
		Country:     request.GetCountry(),
	}
}

// mapProtoUpdateUserRequestToDomainUpdate keeps unset optional fields nil ("do not change").
func mapProtoUpdateUserRequestToDomainUpdate(request *pb.UpdateUserRequest) *domain.UserUpdate {
	return &domain.UserUpdate{
		DisplayName: request.DisplayName,
		Bio:         request.Bio,
		Country:     request.Country,
		IsActive:    request.IsActive,
	}
}

func mapProtoShelfItemRequestToDomain(item *pb.ShelfItemRequest) *domain.ShelfItemInput {
	if item == nil {
		return nil
	}
	return &domain.ShelfItemInput{GameID: item.GetGameId(), Rating: item.Rating, Notes: item.Notes}
}

func formatTimestamp(timestamp time.Time) string {
	return timestamp.UTC().Format(time.RFC3339Nano)
}

func mapDomainShelfItemToProto(item *domain.ShelfItem) *pb.ShelfItem {
	return &pb.ShelfItem{
		GameId:  item.GameID,
		Section: mapDomainSectionToProto(item.Section),
		Rating:  item.Rating,
		AddedAt: formatTimestamp(item.AddedAt),
		Notes:   item.Notes,
	}
}

func mapDomainShelfItemsToProto(items []*domain.ShelfItem) []*pb.ShelfItem {
	if len(items) == 0 {
		return nil
	}
	mappedItems := make([]*pb.ShelfItem, 0, len(items))
	for _, item := range items {
		mappedItems = append(mappedItems, mapDomainShelfItemToProto(item))
	}
	return mappedItems
}

// mapDomainUserToProto maps a user; shelf is the page of the shelf to embed (nil = none).
func mapDomainUserToProto(user *domain.User, shelf []*domain.ShelfItem) *pb.User {
	return &pb.User{
		Id:          user.ID,
		Username:    user.Username,
		DisplayName: user.DisplayName,
		Bio:         user.Bio,
		Country:     user.Country,
		JoinedAt:    formatTimestamp(user.JoinedAt),
		IsActive:    user.IsActive,
		Shelf:       mapDomainShelfItemsToProto(shelf),
	}
}

func mapDomainGetUsersResponseToProto(response *domain.GetUsersResponse) *pb.GetUsersResponse {
	mappedUsers := make([]*pb.User, 0, len(response.Users))
	for _, user := range response.Users {
		mappedUsers = append(mappedUsers, mapDomainUserToProto(user, nil))
	}
	return &pb.GetUsersResponse{Total: response.Total, Users: mappedUsers}
}

func mapDomainGetUserResponseToProto(response *domain.GetUserResponse) *pb.GetUserResponse {
	return &pb.GetUserResponse{
		User:       mapDomainUserToProto(response.User, response.Shelf),
		ShelfTotal: response.ShelfTotal,
	}
}

func mapDomainGetShelfResponseToProto(response *domain.GetShelfResponse) *pb.GetShelfResponse {
	return &pb.GetShelfResponse{Items: mapDomainShelfItemsToProto(response.Items), Total: response.Total}
}
