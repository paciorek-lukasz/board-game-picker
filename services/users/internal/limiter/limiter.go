// Package limiter bounds how many things run at the same time. A caller over the limit is
// told at once that there is no place.
package limiter

import (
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

// TryAcquire takes a place if one is free and never waits. The returned function gives the
// place back; calling it more than once gives back one place. It is nil when there was no
// place.
func (limiter *Limiter) TryAcquire() (release func(), ok bool) {
	select {
	case limiter.places <- struct{}{}:
		var once sync.Once
		return func() { once.Do(func() { <-limiter.places }) }, true
	default:
		return nil, false
	}
}
