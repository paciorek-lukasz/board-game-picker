// Package session runs the housekeeping of sessions.
package session

import (
	"context"
	"log/slog"
	"time"
)

// cleanupTimeout bounds one cleanup, so that a hanging database does not stop the loop.
const cleanupTimeout = 30 * time.Second

// Cleaner deletes the sessions that no token can refresh any more.
type Cleaner interface {
	DeleteDeadSessions(ctx context.Context, now time.Time) (deleted int64, err error)
}

// RunCleanup cleans up on every tick until the context ends. A failed cleanup is logged and
// the next tick tries again.
func RunCleanup(ctx context.Context, cleaner Cleaner, ticks <-chan time.Time, logger *slog.Logger) {
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticks:
			cleanOnce(ctx, cleaner, now, logger)
		}
	}
}

func cleanOnce(ctx context.Context, cleaner Cleaner, now time.Time, logger *slog.Logger) {
	cleanupCtx, cancel := context.WithTimeout(ctx, cleanupTimeout)
	defer cancel()

	deleted, err := cleaner.DeleteDeadSessions(cleanupCtx, now)
	if err != nil {
		logger.ErrorContext(ctx, "cleanup of dead sessions failed", "error", err)
		return
	}
	logger.InfoContext(ctx, "dead sessions cleaned up", "deleted", deleted)
}
