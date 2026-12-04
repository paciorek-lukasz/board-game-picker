// Package service holds the business rules of the users service: validation and the
// translation of storage errors into gRPC status errors. It does not know about protobuf
// messages or SQL.
package service

import (
	"context"

	"github.com/paciorek-lukasz/board-game-picker/services/users/internal/repository"
)

// GameChecker tells whether a game exists in the catalog service. An error means that the
// answer is unknown (the catalog is unavailable), not that the game is missing.
type GameChecker interface {
	GameExists(ctx context.Context, gameID int64) (bool, error)
}

type Service struct {
	userRepository repository.Repository
	gameChecker    GameChecker
}

func New(userRepository repository.Repository, gameChecker GameChecker) *Service {
	return &Service{userRepository: userRepository, gameChecker: gameChecker}
}
