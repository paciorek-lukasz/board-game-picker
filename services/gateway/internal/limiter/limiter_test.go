package limiter

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestNeverMoreThanTheSizeAtOnce(t *testing.T) {
	limiter := New(3)
	var running, mostAtOnce atomic.Int32

	var group sync.WaitGroup
	for range 40 {
		group.Add(1)
		go func() {
			defer group.Done()
			release, err := limiter.Acquire(context.Background())
			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}
			defer release()
			atOnce := running.Add(1)
			for {
				most := mostAtOnce.Load()
				if atOnce <= most || mostAtOnce.CompareAndSwap(most, atOnce) {
					break
				}
			}
			time.Sleep(time.Millisecond)
			running.Add(-1)
		}()
	}
	group.Wait()

	if most := mostAtOnce.Load(); most > 3 {
		t.Errorf("%d at once, want at most 3", most)
	}
}

func TestWaitingEndsWithTheErrorOfTheContext(t *testing.T) {
	limiter := New(1)
	release, err := limiter.Acquire(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer release()

	waiting, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err = limiter.Acquire(waiting)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("got %v, want context.DeadlineExceeded", err)
	}
}

func TestAReleasedPlaceCanBeTakenAgain(t *testing.T) {
	limiter := New(1)
	release, _ := limiter.Acquire(context.Background())
	release()

	waiting, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	again, err := limiter.Acquire(waiting)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	again()
}

func TestReleasingTwiceGivesBackOnePlace(t *testing.T) {
	limiter := New(1)
	release, _ := limiter.Acquire(context.Background())
	release()
	release()

	first, err := limiter.Acquire(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer first()
	waiting, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := limiter.Acquire(waiting); err == nil {
		t.Error("a second place was taken from a limiter of size 1")
	}
}

func TestACanceledContextTakesNoPlace(t *testing.T) {
	limiter := New(1)
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := limiter.Acquire(canceled); err == nil {
		t.Fatal("want an error for a canceled context")
	}

	release, err := limiter.Acquire(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	release()
}

func TestASizeBelowOneIsAProgrammingError(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("want a panic")
		}
	}()
	New(0)
}

func TestTryAcquireDoesNotWaitWhenAllPlacesAreTaken(t *testing.T) {
	limiter := New(2)
	first, ok := limiter.TryAcquire()
	if !ok {
		t.Fatal("want a place in an empty limiter")
	}
	second, ok := limiter.TryAcquire()
	if !ok {
		t.Fatal("want the second place")
	}
	defer second()

	if _, ok := limiter.TryAcquire(); ok {
		t.Error("a third place was taken from a limiter of size 2")
	}

	first()
	first() // giving back twice gives back one place
	again, ok := limiter.TryAcquire()
	if !ok {
		t.Fatal("want the place that was given back")
	}
	defer again()
	if _, ok := limiter.TryAcquire(); ok {
		t.Error("giving a place back twice freed two places")
	}
}
