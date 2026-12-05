package domain

import "errors"

// ErrGameCatalogUnavailable marks a failed check of a game as an outage of the catalog: it is
// down, did not answer in time or its circuit breaker is open. The game may exist, so the
// caller can repeat the request later. Any other error of a check is unexpected (for example a
// rejected call caused by a configuration mistake) and is not worth repeating.
var ErrGameCatalogUnavailable = errors.New("game catalog is unavailable")
