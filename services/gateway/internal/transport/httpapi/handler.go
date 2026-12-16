// Package httpapi is the HTTP side of the gateway.
package httpapi

import (
	"crypto/ed25519"
	"log/slog"
	"net/http"
	"time"

	authpb "github.com/paciorek-lukasz/board-game-picker/proto/auth"
	catalogpb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
	recommendpb "github.com/paciorek-lukasz/board-game-picker/proto/recommendgame"
)

// Options is what NewHandler needs.
type Options struct {
	Logger      *slog.Logger
	MaxInFlight int
	// RequestTimeout is how long a request may take as a whole, calls of the services included.
	RequestTimeout time.Duration

	Auth          authpb.AuthServiceClient
	Catalog       catalogpb.CatalogServiceClient
	RecommendGame recommendpb.RecommendGameServiceClient

	// SecureCookie marks the cookie of the refresh token Secure, so that a browser sends it only
	// over HTTPS. Only local work over plain HTTP needs it off.
	SecureCookie bool
	// AccessTokenPublicKey checks the signature of access tokens.
	AccessTokenPublicKey ed25519.PublicKey
	// RegisterRoutes adds the routes of the API that need a signed-in user; nil adds none. The
	// guard keeps out whoever a route is not for.
	RegisterRoutes func(routes *http.ServeMux, guard Guard)
}

// NewHandler returns the handler of the whole gateway.
func NewHandler(options Options) http.Handler {
	routes := http.NewServeMux()
	routes.HandleFunc("GET "+livenessPath, answerHealthy)
	routes.HandleFunc("GET "+readinessPath, answerHealthy)

	accounts := authHandlers{auth: options.Auth, secureCookie: options.SecureCookie}
	routes.HandleFunc("POST /v1/auth/register", accounts.register)
	routes.HandleFunc("POST /v1/auth/login", accounts.login)
	routes.HandleFunc("POST /v1/auth/refresh", accounts.refresh)
	routes.HandleFunc("POST /v1/auth/logout", accounts.logout)

	games := gamesHandlers{catalog: options.Catalog, recommendGame: options.RecommendGame}
	routes.HandleFunc("GET /v1/game-attributes", games.listGameAttributes)
	routes.HandleFunc("GET /v1/games", games.listGames)
	routes.HandleFunc("GET /v1/games/{id}", games.getGame)
	routes.HandleFunc("GET /v1/games/{id}/similar", games.listSimilarGames)

	if options.RegisterRoutes != nil {
		options.RegisterRoutes(routes, newGuard(options.AccessTokenPublicKey))
	}

	// outermost first: logging sees every answer, also the one of a panic or of a rejection
	handler := answerUnmatchedWithProblem(routes)
	handler = limitRequestTime(options.RequestTimeout, handler)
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
