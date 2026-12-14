package session

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"
)

// fakeCleaner reports every cleanup on calls and fails the first one.
type fakeCleaner struct {
	calls chan time.Time
	count int
}

func (fake *fakeCleaner) DeleteDeadSessions(_ context.Context, now time.Time) (int64, error) {
	fake.count++
	failed := fake.count == 1
	fake.calls <- now
	if failed {
		return 0, errors.New("database is down")
	}
	return 3, nil
}

func TestRunCleanup_CleansOnEveryTickAndSurvivesAFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cleaner := &fakeCleaner{calls: make(chan time.Time)}
	ticks := make(chan time.Time)
	var logs bytes.Buffer
	finished := make(chan struct{})

	go func() {
		defer close(finished)
		RunCleanup(ctx, cleaner, ticks, slog.New(slog.NewTextHandler(&logs, nil)))
	}()

	for hour := 1; hour <= 2; hour++ {
		tickTime := time.Date(2026, 12, 1, hour, 0, 0, 0, time.UTC)
		ticks <- tickTime
		if got := <-cleaner.calls; !got.Equal(tickTime) {
			t.Errorf("cleanup at %v, want %v", got, tickTime)
		}
	}
	cancel()
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("the loop did not end with the context")
	}

	if !strings.Contains(logs.String(), "database is down") || !strings.Contains(logs.String(), "deleted=3") {
		t.Errorf("logs: %s", logs.String())
	}
}
