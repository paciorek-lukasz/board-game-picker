// Package service holds the logic of recommendgame: what to ask the users and catalog services
// and what to answer. It returns gRPC status errors, ready to be sent to the client.
package service

import (
	"context"
	"math/rand/v2"
	"time"

	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
)

// ShelfSource gives the games on the shelf of a user.
type ShelfSource interface {
	GetShelf(ctx context.Context, userID int64, section domain.ShelfSection) ([]domain.ShelfItem, error)
}

// GameSource gives games of the catalog.
type GameSource interface {
	GetGames(ctx context.Context, query domain.GameQuery) (games []domain.Game, total int64, err error)
	GetGameAttributes(ctx context.Context) (domain.GameAttributes, error)
}

type Service struct {
	shelves        ShelfSource
	games          GameSource
	requestTimeout time.Duration
	// pickIndex returns a number from 0 to count-1, each equally likely
	pickIndex func(count int) int
}

// New creates the service. requestTimeout is the budget of one whole request.
func New(shelves ShelfSource, games GameSource, requestTimeout time.Duration) *Service {
	return &Service{shelves: shelves, games: games, requestTimeout: requestTimeout, pickIndex: rand.IntN}
}
