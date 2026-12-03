// Package service holds the business rules of the users service: validation and the
// translation of storage errors into gRPC status errors. It does not know about protobuf
// messages or SQL.
package service

import (
	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/repository"
)

type Service struct {
	userRepository repository.Repository
}

func New(userRepository repository.Repository) *Service {
	return &Service{userRepository: userRepository}
}
