package gameindex

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/paciorek-lukasz/board-game-picker/services/recommendgame/internal/domain"
)

// fakeCatalog serves pages of the games it holds, the ones the query asks for by type.
type fakeCatalog struct {
	mutex      sync.Mutex
	games      []domain.Game
	failOffset int32 // the page at this offset fails with failure; -1 = none
	failure    error
	release    chan struct{} // when set, every page waits for it to be closed
	started    chan struct{} // when set, receives one value when the first page starts
	calls      atomic.Int32
	running    atomic.Int32
	mostAtOnce atomic.Int32
}

func newFakeCatalog(games ...domain.Game) *fakeCatalog {
	return &fakeCatalog{games: games, failOffset: -1}
}

func (catalog *fakeCatalog) setGames(games ...domain.Game) {
	catalog.mutex.Lock()
	defer catalog.mutex.Unlock()
	catalog.games = games
}

func (catalog *fakeCatalog) GetGames(ctx context.Context, query domain.GameQuery) ([]domain.Game, int64, error) {
	catalog.calls.Add(1)
	atOnce := catalog.running.Add(1)
	defer catalog.running.Add(-1)
	for {
		most := catalog.mostAtOnce.Load()
		if atOnce <= most || catalog.mostAtOnce.CompareAndSwap(most, atOnce) {
			break
		}
	}
	if catalog.started != nil {
		select {
		case catalog.started <- struct{}{}:
		default:
		}
	}
	if catalog.release != nil {
		select {
		case <-catalog.release:
		case <-ctx.Done():
			return nil, 0, ctx.Err()
		}
	}
	time.Sleep(2 * time.Millisecond) // lets the other pages start meanwhile

	if query.Offset == catalog.failOffset {
		return nil, 0, catalog.failure
	}
	catalog.mutex.Lock()
	defer catalog.mutex.Unlock()
	var matching []domain.Game
	for _, game := range catalog.games {
		if len(query.Types) == 0 || game.Type == query.Types[0] {
			matching = append(matching, game)
		}
	}
	from := min(int(query.Offset), len(matching))
	to := min(from+int(query.Limit), len(matching))
	return matching[from:to], int64(len(matching)), nil
}

type fakeClock struct {
	mutex sync.Mutex
	now   time.Time
}

func (clock *fakeClock) Now() time.Time {
	clock.mutex.Lock()
	defer clock.mutex.Unlock()
	return clock.now
}

func (clock *fakeClock) advance(duration time.Duration) {
	clock.mutex.Lock()
	defer clock.mutex.Unlock()
	clock.now = clock.now.Add(duration)
}

func boardGames(count int) []domain.Game {
	games := make([]domain.Game, 0, count)
	for id := 1; id <= count; id++ {
		games = append(games, domain.Game{
			ID: int64(id), Type: domain.GameTypeBoardGame, Description: "a long description that is not kept",
			Categories: []string{fmt.Sprintf("category-%d", id%7)}, Mechanics: []string{fmt.Sprintf("mechanic-%d", id%5)},
			Stats: domain.GameStats{BayesAverage: float64(id % 10)},
		})
	}
	return games
}

func newTestIndex(catalog *fakeCatalog, clock *fakeClock) *Index {
	return New(catalog, Settings{TTL: time.Minute, LoadTimeout: 5 * time.Second, Now: clock.Now})
}

func TestSnapshotHoldsEveryBoardGameFromAllPages(t *testing.T) {
	games := boardGames(1200) // three pages of 500
	games = append(games, domain.Game{ID: 5000, Type: "boardgameexpansion", Categories: []string{"Economic"}})
	catalog := newFakeCatalog(games...)

	snapshot, err := newTestIndex(catalog, &fakeClock{now: time.Unix(0, 0)}).Snapshot(context.Background())

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(snapshot.Profiles) != 1200 {
		t.Errorf("got %d profiles, want 1200 (expansions are not in the index)", len(snapshot.Profiles))
	}
	if snapshot.Dictionary == nil {
		t.Error("the snapshot has no dictionary")
	}
}

func TestSnapshotAsksForAtMostFourPagesAtOnce(t *testing.T) {
	catalog := newFakeCatalog(boardGames(5000)...) // ten pages

	if _, err := newTestIndex(catalog, &fakeClock{now: time.Unix(0, 0)}).Snapshot(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if most := catalog.mostAtOnce.Load(); most > 4 {
		t.Errorf("%d pages at once, want at most 4", most)
	}
}

func TestSnapshotKeepsAGameOnceWhenTwoPagesShowIt(t *testing.T) {
	// a change in the catalog while it is read page by page can show a game twice
	games := boardGames(600)
	games[500] = games[499] // the first game of the second page repeats the last of the first
	catalog := newFakeCatalog(games...)

	snapshot, err := newTestIndex(catalog, &fakeClock{now: time.Unix(0, 0)}).Snapshot(context.Background())

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	seen := map[int64]bool{}
	for _, profile := range snapshot.Profiles {
		if seen[profile.GameID] {
			t.Fatalf("game %d is in the index twice", profile.GameID)
		}
		seen[profile.GameID] = true
	}
}

func TestSnapshotReadsTheCatalogOnceWithinTheTTL(t *testing.T) {
	catalog := newFakeCatalog(boardGames(100)...)
	clock := &fakeClock{now: time.Unix(0, 0)}
	index := newTestIndex(catalog, clock)

	first, _ := index.Snapshot(context.Background())
	clock.advance(59 * time.Second)
	second, err := index.Snapshot(context.Background())

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if first != second {
		t.Error("the snapshot was built again within the TTL")
	}
	if calls := catalog.calls.Load(); calls != 1 {
		t.Errorf("%d catalog calls, want 1", calls)
	}
}

func TestSnapshotIsBuiltAgainAfterTheTTL(t *testing.T) {
	catalog := newFakeCatalog(boardGames(100)...)
	clock := &fakeClock{now: time.Unix(0, 0)}
	index := newTestIndex(catalog, clock)
	if _, err := index.Snapshot(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	catalog.setGames(boardGames(150)...)
	clock.advance(time.Minute)
	snapshot, err := index.Snapshot(context.Background())

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(snapshot.Profiles) != 150 {
		t.Errorf("got %d profiles, want 150 (the new state of the catalog)", len(snapshot.Profiles))
	}
}

func TestManyCallersAtTheSameTimeBuildTheSnapshotOnce(t *testing.T) {
	catalog := newFakeCatalog(boardGames(100)...)
	catalog.release = make(chan struct{})
	catalog.started = make(chan struct{}, 1)
	index := newTestIndex(catalog, &fakeClock{now: time.Unix(0, 0)})

	const callers = 20
	snapshots := make([]*Snapshot, callers)
	var group sync.WaitGroup
	for caller := range callers {
		group.Add(1)
		go func() {
			defer group.Done()
			snapshots[caller], _ = index.Snapshot(context.Background())
		}()
	}
	<-catalog.started
	time.Sleep(20 * time.Millisecond) // the rest of the callers join the load that is running
	close(catalog.release)
	group.Wait()

	for caller, snapshot := range snapshots {
		if snapshot == nil || snapshot != snapshots[0] {
			t.Fatalf("caller %d got a different snapshot", caller)
		}
	}
	if calls := catalog.calls.Load(); calls != 1 {
		t.Errorf("%d catalog calls, want 1 (one page)", calls)
	}
}

func TestAFailedPageFailsTheWholeSnapshot(t *testing.T) {
	// an index made of a part of the games would look right and be wrong
	catalog := newFakeCatalog(boardGames(1200)...)
	catalog.failOffset = 500
	catalog.failure = errors.New("page failed")

	snapshot, err := newTestIndex(catalog, &fakeClock{now: time.Unix(0, 0)}).Snapshot(context.Background())

	if err == nil || snapshot != nil {
		t.Fatalf("got snapshot %v and error %v, want an error", snapshot, err)
	}
}

func TestAFailedBuildIsNotKeptAndTheNextCallTriesAgain(t *testing.T) {
	catalog := newFakeCatalog(boardGames(100)...)
	catalog.failOffset = 0
	catalog.failure = errors.New("catalog down")
	index := newTestIndex(catalog, &fakeClock{now: time.Unix(0, 0)})
	if _, err := index.Snapshot(context.Background()); err == nil {
		t.Fatal("want an error while the catalog is down")
	}

	catalog.failOffset = -1
	snapshot, err := index.Snapshot(context.Background())

	if err != nil || len(snapshot.Profiles) != 100 {
		t.Fatalf("got %v and error %v, want the 100 games once the catalog is back", snapshot, err)
	}
}

// After the TTL the old snapshot is not used when the catalog cannot be read: the answer would
// look like a fresh one (ADR 0002, point 16).
func TestAFailedBuildAfterTheTTLGivesAnErrorNotTheOldSnapshot(t *testing.T) {
	catalog := newFakeCatalog(boardGames(100)...)
	clock := &fakeClock{now: time.Unix(0, 0)}
	index := newTestIndex(catalog, clock)
	if _, err := index.Snapshot(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	catalog.failOffset = 0
	catalog.failure = errors.New("catalog down")
	clock.advance(2 * time.Minute)
	snapshot, err := index.Snapshot(context.Background())

	if err == nil || snapshot != nil {
		t.Fatalf("got snapshot %v and error %v, want an error", snapshot, err)
	}
}

// A caller that gives up does not stop the build the others wait for.
func TestACallerThatGivesUpDoesNotStopTheBuild(t *testing.T) {
	catalog := newFakeCatalog(boardGames(100)...)
	catalog.release = make(chan struct{})
	catalog.started = make(chan struct{}, 1)
	index := newTestIndex(catalog, &fakeClock{now: time.Unix(0, 0)})

	impatient, cancel := context.WithCancel(context.Background())
	gaveUp := make(chan error, 1)
	go func() {
		_, err := index.Snapshot(impatient)
		gaveUp <- err
	}()
	<-catalog.started
	cancel()
	if err := <-gaveUp; !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}

	close(catalog.release)
	snapshot, err := index.Snapshot(context.Background())

	if err != nil || len(snapshot.Profiles) != 100 {
		t.Fatalf("got %v and error %v, want the finished snapshot", snapshot, err)
	}
	if calls := catalog.calls.Load(); calls != 1 {
		t.Errorf("%d catalog calls, want 1: the build of the first caller was used", calls)
	}
}
