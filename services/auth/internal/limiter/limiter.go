// Package limiter bounds how many things run at the same time. A caller over the limit either
// waits for a place, no longer than its context allows (Acquire), or is told at once that
// there is none (TryAcquire).
package limiter

import (
	"context"
	"fmt"
	"sync"
)

// Limiter has a fixed number of places.
type Limiter struct {
	places chan struct{}
}

// New creates a limiter of the given size, which must be at least 1. A smaller size is a bug
// of the caller (the configuration checks it), not something to fix silently.
func New(size int) *Limiter {
	if size < 1 {
		panic(fmt.Sprintf("limiter: size must be at least 1, got %d", size))
	}
	return &Limiter{places: make(chan struct{}, size)}
}

// Acquire takes a place, waiting while all are taken. The returned function gives the place
// back; calling it more than once gives back one place. When the context ends first, no place
// is taken and the error is the one of the context.
func (limiter *Limiter) Acquire(ctx context.Context) (release func(), err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case limiter.places <- struct{}{}:
		return limiter.releaseOnce(), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// TryAcquire takes a place if one is free and never waits. The returned function gives the
// place back, as with Acquire; it is nil when there was no place.
func (limiter *Limiter) TryAcquire() (release func(), ok bool) {
	select {
	case limiter.places <- struct{}{}:
		return limiter.releaseOnce(), true
	default:
		return nil, false
	}
}

func (limiter *Limiter) releaseOnce() func() {
	var once sync.Once
	return func() { once.Do(func() { <-limiter.places }) }
}
