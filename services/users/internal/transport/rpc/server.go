package rpc

import (
	"context"
	"time"

	pb "github.com/paciorek-lukasz/board-game-picker/proto/users"
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/domain"
)

// userService is what the gRPC handlers need from the service layer.
type userService interface {
	GetUsers(ctx context.Context, request *domain.GetUsersRequest) (*domain.GetUsersResponse, error)
	GetUser(ctx context.Context, request *domain.GetUserRequest) (*domain.GetUserResponse, error)
	AddUser(ctx context.Context, newUser *domain.NewUser) (*domain.User, error)
	UpdateUser(ctx context.Context, ref domain.UserRef, userUpdate *domain.UserUpdate) (*domain.User, error)
	DeleteUser(ctx context.Context, ref domain.UserRef) (bool, error)
	GetShelf(ctx context.Context, request *domain.GetShelfRequest) (*domain.GetShelfResponse, error)
	AddToShelf(ctx context.Context, ref domain.UserRef, section domain.ShelfSection, input *domain.ShelfItemInput) (*domain.ShelfItem, error)
	RemoveFromShelf(ctx context.Context, ref domain.UserRef, gameID int64) (bool, error)
}

type GrpcServer struct {
	userService userService

	pb.UnimplementedUsersServiceServer
}

func NewGrpcServer(userService userService) *GrpcServer {
	return &GrpcServer{userService: userService}
}

// handlerTimeout bounds every call, including the calls to other services made on its behalf.
const handlerTimeout = 3 * time.Second

// The handlers only translate between proto and domain. The service returns gRPC statuses,
// so its errors are passed to the client as they are.

func (server *GrpcServer) GetUsers(ctx context.Context, request *pb.GetUsersRequest) (*pb.GetUsersResponse, error) {
	domainRequest, err := mapProtoGetUsersRequestToDomain(request)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, handlerTimeout)
	defer cancel()

	response, err := server.userService.GetUsers(ctx, domainRequest)
	if err != nil {
		return nil, err
	}

	return mapDomainGetUsersResponseToProto(response), nil
}

func (server *GrpcServer) GetUser(ctx context.Context, request *pb.GetUserRequest) (*pb.GetUserResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, handlerTimeout)
	defer cancel()

	response, err := server.userService.GetUser(ctx, &domain.GetUserRequest{
		Ref:          mapSelectorToDomainUserRef(request.GetId(), request.GetUsername()),
		IncludeShelf: request.GetIncludeShelf(),
		ShelfLimit:   request.GetShelfLimit(),
		ShelfOffset:  request.GetShelfOffset(),
	})
	if err != nil {
		return nil, err
	}

	return mapDomainGetUserResponseToProto(response), nil
}

func (server *GrpcServer) AddUser(ctx context.Context, request *pb.AddUserRequest) (*pb.AddUserResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, handlerTimeout)
	defer cancel()

	storedUser, err := server.userService.AddUser(ctx, mapProtoAddUserRequestToDomain(request))
	if err != nil {
		return nil, err
	}

	return &pb.AddUserResponse{User: mapDomainUserToProto(storedUser, nil)}, nil
}

func (server *GrpcServer) UpdateUser(ctx context.Context, request *pb.UpdateUserRequest) (*pb.UpdateUserResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, handlerTimeout)
	defer cancel()

	updatedUser, err := server.userService.UpdateUser(ctx,
		mapSelectorToDomainUserRef(request.GetId(), request.GetUsername()),
		mapProtoUpdateUserRequestToDomainUpdate(request))
	if err != nil {
		return nil, err
	}

	return &pb.UpdateUserResponse{User: mapDomainUserToProto(updatedUser, nil)}, nil
}

func (server *GrpcServer) DeleteUser(ctx context.Context, request *pb.DeleteUserRequest) (*pb.DeleteUserResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, handlerTimeout)
	defer cancel()

	deleted, err := server.userService.DeleteUser(ctx, mapSelectorToDomainUserRef(request.GetId(), request.GetUsername()))
	if err != nil {
		return nil, err
	}

	return &pb.DeleteUserResponse{Deleted: deleted}, nil
}

func (server *GrpcServer) GetShelf(ctx context.Context, request *pb.GetShelfRequest) (*pb.GetShelfResponse, error) {
	section, err := mapProtoSectionToDomain(request.GetSection())
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, handlerTimeout)
	defer cancel()

	response, err := server.userService.GetShelf(ctx, &domain.GetShelfRequest{
		Ref:     mapSelectorToDomainUserRef(request.GetId(), request.GetUsername()),
		Section: section,
		Limit:   request.GetLimit(),
		Offset:  request.GetOffset(),
	})
	if err != nil {
		return nil, err
	}

	return mapDomainGetShelfResponseToProto(response), nil
}

func (server *GrpcServer) AddToShelf(ctx context.Context, request *pb.AddToShelfRequest) (*pb.AddToShelfResponse, error) {
	section, err := mapProtoSectionToDomain(request.GetSection())
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, handlerTimeout)
	defer cancel()

	storedItem, err := server.userService.AddToShelf(ctx,
		mapSelectorToDomainUserRef(request.GetId(), request.GetUsername()),
		section,
		mapProtoShelfItemRequestToDomain(request.GetItem()))
	if err != nil {
		return nil, err
	}

	return &pb.AddToShelfResponse{Item: mapDomainShelfItemToProto(storedItem)}, nil
}

func (server *GrpcServer) RemoveFromShelf(ctx context.Context, request *pb.RemoveFromShelfRequest) (*pb.RemoveFromShelfResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, handlerTimeout)
	defer cancel()

	removed, err := server.userService.RemoveFromShelf(ctx,
		mapSelectorToDomainUserRef(request.GetId(), request.GetUsername()), request.GetGameId())
	if err != nil {
		return nil, err
	}

	return &pb.RemoveFromShelfResponse{Removed: removed}, nil
}
