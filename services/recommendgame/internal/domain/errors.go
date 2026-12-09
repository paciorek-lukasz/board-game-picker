package domain

import "errors"

// ErrCatalogUnavailable marks a failed call to the catalog as an outage: it is down, did not
// answer in time or its circuit breaker is open. The request may be repeated later.
var ErrCatalogUnavailable = errors.New("catalog service is unavailable")

// ErrUsersUnavailable is the same for the users service.
var ErrUsersUnavailable = errors.New("users service is unavailable")

// ErrUserNotFound means that the users service has no such user.
var ErrUserNotFound = errors.New("user not found")
