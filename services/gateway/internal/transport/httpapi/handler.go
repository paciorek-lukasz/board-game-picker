// Package httpapi is the HTTP side of the gateway.
package httpapi

import (
	"crypto/ed25519"
	"log/slog"
	"net/http"
	"net/netip"
	"time"

	authpb "github.com/paciorek-lukasz/board-game-picker/proto/auth"
	catalogpb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
	recommendpb "github.com/paciorek-lukasz/board-game-picker/proto/recommendgame"
	userspb "github.com/paciorek-lukasz/board-game-picker/proto/users"
)

// Options is what NewHandler needs.
type Options struct {
	Logger      *slog.Logger
	MaxInFlight int
	// RequestTimeout is how long a request may take as a whole, calls of the services included.
	RequestTimeout time.Duration

	Auth          authpb.AuthServiceClient
	Users         userspb.UsersServiceClient
	Catalog       catalogpb.CatalogServiceClient
	RecommendGame recommendpb.RecommendGameServiceClient

	// RateLimits and TrustedProxies: how much a client may send, and the networks of the proxies
	// that tell the address of the client in X-Forwarded-For (none: nobody is believed).
	RateLimits     RateLimits
	TrustedProxies []netip.Prefix
	// Now is the clock of the rate limits; nil is the real one.
	Now func() time.Time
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

	now := options.Now
	if now == nil {
		now = time.Now
	}
	guard := newGuard(options.AccessTokenPublicKey,
		newKeyedLimiter(options.RateLimits.RequestsPerMinutePerAccount, options.RateLimits.MaxTrackedKeys, now))
	profiles := profileHandlers{users: options.Users}
	routes.HandleFunc("GET /v1/me", guard.RequireUser(profiles.getOwnProfile))
	routes.HandleFunc("PATCH /v1/me", guard.RequireUser(profiles.changeOwnProfile))
	routes.HandleFunc("GET /v1/users/{username}", guard.RequireUser(profiles.getPublicProfile))

	shelves := shelfHandlers{users: options.Users, catalog: options.Catalog}
	routes.HandleFunc("GET /v1/me/shelf", guard.RequireUser(shelves.listShelf))
	routes.HandleFunc("PUT /v1/me/shelf/{game_id}", guard.RequireUser(shelves.putGameOnShelf))
	routes.HandleFunc("DELETE /v1/me/shelf/{game_id}", guard.RequireUser(shelves.takeGameOffShelf))

	recommendations := recommendationHandlers{recommendGame: options.RecommendGame}
	routes.HandleFunc("GET /v1/me/recommendations", guard.RequireUser(recommendations.recommendNewGames))
	routes.HandleFunc("GET /v1/me/recommendations/based-on-ratings", guard.RequireUser(recommendations.recommendGamesLikeTheLikedOnes))
	routes.HandleFunc("GET /v1/me/tonight", guard.RequireUser(recommendations.drawGameForTonight))

	admin := adminHandlers{users: options.Users, auth: options.Auth}
	routes.HandleFunc("GET /v1/admin/users", guard.RequireAdmin(admin.listUsers))
	routes.HandleFunc("PUT /v1/admin/users/{id}/role", guard.RequireAdmin(admin.changeRole))
	routes.HandleFunc("PATCH /v1/admin/users/{id}", guard.RequireAdmin(admin.changeAccountState))

	games := gamesHandlers{catalog: options.Catalog, recommendGame: options.RecommendGame}
	routes.HandleFunc("GET /v1/game-attributes", games.listGameAttributes)
	routes.HandleFunc("GET /v1/games", games.listGames)
	routes.HandleFunc("GET /v1/games/{id}", games.getGame)
	routes.HandleFunc("GET /v1/games/{id}/similar", games.listSimilarGames)

	if options.RegisterRoutes != nil {
		options.RegisterRoutes(routes, guard)
	}

	// outermost first: logging sees every answer, also the one of a panic or of a rejection
	handler := answerUnmatchedWithProblem(routes)
	handler = limitRequestTime(options.RequestTimeout, handler)
	handler = limitInFlight(options.MaxInFlight, handler)
	handler = limitRatePerAddress(options.RateLimits, options.TrustedProxies, now, handler)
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
