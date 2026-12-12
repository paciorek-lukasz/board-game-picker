// Package gameindex keeps a compact copy of the base games of the catalog: for every game only
// what is needed to compare it with another (see scoring.Profile). Finding games like a given
// one then needs no call to the catalog and no games in memory, only the index, which is a
// few megabytes whatever the traffic.
package gameindex

import (
	"context"
	"slices"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/singleflight"

	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/scoring"
)

const (
	// gamesPerPage is the largest page of the catalog.
	gamesPerPage = 500
	// maxPagesAtOnce limits how many pages one build asks the catalog for at the same time.
	maxPagesAtOnce = 4
)

// Source gives games of the catalog.
type Source interface {
	GetGames(ctx context.Context, query domain.GameQuery) (games []domain.Game, total int64, err error)
}

// Settings of the index.
type Settings struct {
	// TTL is how long a snapshot is used. After it the next call builds a new one.
	TTL time.Duration
	// LoadTimeout is the budget of one build. A build does not depend on the caller that
	// started it, so that a caller who gives up does not spoil it for the others.
	LoadTimeout time.Duration
	// Now is the clock; time.Now when nil.
	Now func() time.Time
}

// Snapshot is the state of the catalog at one moment. It is not changed, so any number of
// goroutines may use it.
type Snapshot struct {
	Dictionary *scoring.FeatureDictionary
	Profiles   []scoring.Profile // base games, by id
}

// Index builds snapshots when they are needed and keeps the last one for the TTL.
type Index struct {
	source   Source
	settings Settings

	mutex   sync.Mutex
	current *Snapshot
	builtAt time.Time

	building singleflight.Group // callers that come while a build runs wait for it
}

// New creates an index. Nothing is read until the first Snapshot call, so that the service
// starts without the catalog.
func New(source Source, settings Settings) *Index {
	if settings.Now == nil {
		settings.Now = time.Now
	}
	return &Index{source: source, settings: settings}
}

// Snapshot returns the snapshot, built again when the last one is older than the TTL. A build
// that fails is an error for the callers that waited for it, and the next call tries again: an
// old snapshot is not served instead, because the answer would look fresh and not be.
func (index *Index) Snapshot(ctx context.Context) (*Snapshot, error) {
	if snapshot := index.fresh(); snapshot != nil {
		return snapshot, nil
	}

	result := index.building.DoChan("build", func() (any, error) {
		// another build may have finished between the check above and getting here
		if snapshot := index.fresh(); snapshot != nil {
			return snapshot, nil
		}
		buildCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), index.settings.LoadTimeout)
		defer cancel()
		snapshot, err := index.build(buildCtx)
		if err != nil {
			return nil, err
		}
		index.mutex.Lock()
		index.current, index.builtAt = snapshot, index.settings.Now()
		index.mutex.Unlock()
		return snapshot, nil
	})

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case built := <-result:
		if built.Err != nil {
			return nil, built.Err
		}
		return built.Val.(*Snapshot), nil
	}
}

// fresh is the snapshot if it is not older than the TTL, otherwise nil.
func (index *Index) fresh() *Snapshot {
	index.mutex.Lock()
	defer index.mutex.Unlock()
	if index.current != nil && index.settings.Now().Sub(index.builtAt) < index.settings.TTL {
		return index.current
	}
	return nil
}

// build reads every page of the base games: the first one tells how many there are, the others
// are asked for at the same time. A failure of any page fails the whole build, because an index
// made of a part of the games would look right and be wrong.
func (index *Index) build(ctx context.Context) (*Snapshot, error) {
	query := domain.GameQuery{Types: []string{domain.GameTypeBoardGame}, Limit: gamesPerPage}
	firstPage, total, err := index.source.GetGames(ctx, query)
	if err != nil {
		return nil, err
	}

	pageCount := max(1, int((total+gamesPerPage-1)/gamesPerPage))
	pages := make([][]domain.Game, pageCount)
	pages[0] = withoutDescriptions(firstPage)

	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(maxPagesAtOnce)
	for pageNumber := 1; pageNumber < pageCount; pageNumber++ {
		pageQuery := query
		pageQuery.Offset = int32(pageNumber) * gamesPerPage
		group.Go(func() error {
			games, _, err := index.source.GetGames(groupCtx, pageQuery)
			pages[pageNumber] = withoutDescriptions(games)
			return err
		})
	}
	if err := group.Wait(); err != nil {
		return nil, err
	}

	games := withoutRepeatedGames(slices.Concat(pages...))
	dictionary := scoring.NewFeatureDictionary(games)
	return &Snapshot{Dictionary: dictionary, Profiles: dictionary.ProfilesOf(games)}, nil
}

// withoutDescriptions keeps what the index needs of a page, so that the descriptions and the
// rest of the games are freed as soon as the page is read.
func withoutDescriptions(games []domain.Game) []domain.Game {
	kept := make([]domain.Game, 0, len(games))
	for _, game := range games {
		kept = append(kept, domain.Game{
			ID:         game.ID,
			Mechanics:  game.Mechanics,
			Categories: game.Categories,
			Stats:      domain.GameStats{BayesAverage: game.Stats.BayesAverage},
		})
	}
	return kept
}

// withoutRepeatedGames keeps the first occurrence of every game: a change in the catalog while
// it is read page by page can show a game twice.
func withoutRepeatedGames(games []domain.Game) []domain.Game {
	seen := make(map[int64]bool, len(games))
	return slices.DeleteFunc(games, func(game domain.Game) bool {
		repeated := seen[game.ID]
		seen[game.ID] = true
		return repeated
	})
}
