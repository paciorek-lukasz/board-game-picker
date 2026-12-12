// Package service holds the logic of recommendgame: what to ask the users and catalog services
// and what to answer. It returns gRPC status errors, ready to be sent to the client.
package service

import (
	"context"
	"math/rand/v2"
	"time"

	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/gameindex"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/limiter"
)

const (
	// defaultIndexTTL is how long the index of the catalog is used before it is read again.
	defaultIndexTTL = 5 * time.Minute
	// defaultIndexLoadTimeout is the budget of reading the whole catalog into the index. It is
	// longer than a request: the first request after a start waits for it, and a request that
	// gives up does not stop it.
	defaultIndexLoadTimeout = 10 * time.Second
	// defaultMaxConcurrentRanking is how many requests compare games at the same time.
	defaultMaxConcurrentRanking = 8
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
	index          *gameindex.Index
	ranking        *limiter.Limiter // bounds the requests that compare games at the same time
	requestTimeout time.Duration
	// pickIndex returns a number from 0 to count-1, each equally likely
	pickIndex func(count int) int
}

// Option changes a default of the service.
type Option func(*settings)

type settings struct {
	indexTTL             time.Duration
	maxConcurrentRanking int
}

// WithIndexTTL sets how long the index of the catalog is used before it is read again.
func WithIndexTTL(ttl time.Duration) Option {
	return func(settings *settings) { settings.indexTTL = ttl }
}

// WithMaxConcurrentRanking sets how many requests compare games at the same time. Games are
// compared in memory, so this bounds the CPU and memory that ranking takes, not the calls to
// the other services.
func WithMaxConcurrentRanking(places int) Option {
	return func(settings *settings) { settings.maxConcurrentRanking = places }
}

// New creates the service. requestTimeout is the budget of one whole request.
func New(shelves ShelfSource, games GameSource, requestTimeout time.Duration, options ...Option) *Service {
	chosen := settings{indexTTL: defaultIndexTTL, maxConcurrentRanking: defaultMaxConcurrentRanking}
	for _, option := range options {
		option(&chosen)
	}
	return &Service{
		shelves:        shelves,
		games:          games,
		index:          gameindex.New(games, gameindex.Settings{TTL: chosen.indexTTL, LoadTimeout: defaultIndexLoadTimeout}),
		ranking:        limiter.New(chosen.maxConcurrentRanking),
		requestTimeout: requestTimeout,
		pickIndex:      rand.IntN,
	}
}
