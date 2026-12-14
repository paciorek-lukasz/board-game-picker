// Package rpc is the gRPC transport of the auth service.
package rpc

import (
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/paciorek-lukasz/board-game-picker/proto/auth"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/domain"
)

// authService is what the gRPC handlers need from the service layer.
type authService interface {
	Register(ctx context.Context, username, password, displayName string) (*domain.SignedIn, error)
	Login(ctx context.Context, username, password string) (*domain.SignedIn, error)
	Refresh(ctx context.Context, refreshToken string) (*domain.Tokens, error)
	Logout(ctx context.Context, refreshToken string) error
	SetRole(ctx context.Context, userID int64, role domain.Role) error
}

type GrpcServer struct {
	authService authService

	pb.UnimplementedAuthServiceServer
}

func NewGrpcServer(authService authService) *GrpcServer {
	return &GrpcServer{authService: authService}
}

// handlerTimeout bounds every call: the wait for a place to hash a password and the calls to
// the users service included.
const handlerTimeout = 3 * time.Second

// The handlers only translate between proto and domain. The service returns gRPC statuses,
// so its errors are passed to the client as they are.

func (server *GrpcServer) Register(ctx context.Context, request *pb.RegisterRequest) (*pb.RegisterResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, handlerTimeout)
	defer cancel()

	signedIn, err := server.authService.Register(ctx, request.GetUsername(), request.GetPassword(), request.GetDisplayName())
	if err != nil {
		return nil, err
	}
	return &pb.RegisterResponse{UserId: signedIn.UserID, Tokens: mapDomainTokensToProto(signedIn.Tokens)}, nil
}

func (server *GrpcServer) Login(ctx context.Context, request *pb.LoginRequest) (*pb.LoginResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, handlerTimeout)
	defer cancel()

	signedIn, err := server.authService.Login(ctx, request.GetUsername(), request.GetPassword())
	if err != nil {
		return nil, err
	}
	return &pb.LoginResponse{UserId: signedIn.UserID, Tokens: mapDomainTokensToProto(signedIn.Tokens)}, nil
}

func (server *GrpcServer) Refresh(ctx context.Context, request *pb.RefreshRequest) (*pb.RefreshResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, handlerTimeout)
	defer cancel()

	tokens, err := server.authService.Refresh(ctx, request.GetRefreshToken())
	if err != nil {
		return nil, err
	}
	return &pb.RefreshResponse{Tokens: mapDomainTokensToProto(*tokens)}, nil
}

func (server *GrpcServer) Logout(ctx context.Context, request *pb.LogoutRequest) (*pb.LogoutResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, handlerTimeout)
	defer cancel()

	if err := server.authService.Logout(ctx, request.GetRefreshToken()); err != nil {
		return nil, err
	}
	return &pb.LogoutResponse{}, nil
}

func (server *GrpcServer) SetRole(ctx context.Context, request *pb.SetRoleRequest) (*pb.SetRoleResponse, error) {
	role, err := mapProtoRoleToDomain(request.GetRole())
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, handlerTimeout)
	defer cancel()

	if err := server.authService.SetRole(ctx, request.GetUserId(), role); err != nil {
		return nil, err
	}
	return &pb.SetRoleResponse{}, nil
}

func mapProtoRoleToDomain(role pb.Role) (domain.Role, error) {
	switch role {
	case pb.Role_ROLE_USER:
		return domain.RoleUser, nil
	case pb.Role_ROLE_ADMIN:
		return domain.RoleAdmin, nil
	default:
		return "", status.Error(codes.InvalidArgument, "role must be user or admin")
	}
}

func mapDomainTokensToProto(tokens domain.Tokens) *pb.TokenPair {
	return &pb.TokenPair{
		AccessToken:          tokens.AccessToken,
		AccessTokenExpiresAt: tokens.AccessTokenExpiresAt.UTC().Format(time.RFC3339),
		RefreshToken:         tokens.RefreshToken,
	}
}
