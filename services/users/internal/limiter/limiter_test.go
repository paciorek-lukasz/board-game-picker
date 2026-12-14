package limiter

import "testing"

func TestTryAcquireGivesAtMostTheSizeOfPlacesAndNeverWaits(t *testing.T) {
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

func TestASizeBelowOneIsAProgrammingError(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("want a panic")
		}
	}()
	New(0)
}
