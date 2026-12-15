// Package httpapi is the HTTP side of the gateway.
package httpapi

import (
	"log/slog"
	"net/http"
)

// Options is what NewHandler needs.
type Options struct {
	Logger      *slog.Logger
	MaxInFlight int
	// RegisterRoutes adds the routes of the API; nil adds none.
	RegisterRoutes func(routes *http.ServeMux)
}

// NewHandler returns the handler of the whole gateway.
func NewHandler(options Options) http.Handler {
	routes := http.NewServeMux()
	routes.HandleFunc("GET "+livenessPath, answerHealthy)
	routes.HandleFunc("GET "+readinessPath, answerHealthy)
	if options.RegisterRoutes != nil {
		options.RegisterRoutes(routes)
	}

	// outermost first: logging sees every answer, also the one of a panic or of a rejection
	handler := answerUnmatchedWithProblem(routes)
	handler = limitInFlight(options.MaxInFlight, handler)
	handler = recoverPanics(options.Logger, handler)
	return logRequests(options.Logger, handler)
}

const (
	livenessPath  = "/healthz"
	readinessPath = "/readyz"
)

func isHealthCheck(path string) bool {
	return path == livenessPath || path == readinessPath
}

// answerHealthy tells that the gateway itself works. The services behind it are not asked: the
// failure of one of them must not take the gateway, and every other route, out of use.
func answerHealthy(writer http.ResponseWriter, _ *http.Request) {
	writer.WriteHeader(http.StatusOK)
}
