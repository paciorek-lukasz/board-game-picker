package httpapi

import (
	"context"
	"crypto/ed25519"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/golang-jwt/jwt/v5"
)

// Role is what a user may do. It comes from the access token and can be up to 15 minutes out of
// date after a change (ADR 0003).
type Role string

const (
	RoleUser  Role = "user"
	RoleAdmin Role = "admin"
)

// Reasons of a 401 answer, for programs: a client that gets TokenExpired refreshes the token and
// repeats the request, one that gets InvalidToken has to sign in again.
const (
	reasonInvalidToken = "INVALID_TOKEN"
	reasonTokenExpired = "TOKEN_EXPIRED"
)

// Caller is who sent a request, according to its access token.
type Caller struct {
	UserID int64
	Role   Role
}

type callerContextKey struct{}

// CallerOf returns who sent the request; ok is false for a request that went through no guard.
func CallerOf(ctx context.Context) (caller Caller, ok bool) {
	caller, ok = ctx.Value(callerContextKey{}).(Caller)
	return caller, ok
}

// Guard keeps out of a route whoever the route is not for. Auth is not asked: the access token is
// signed with a key whose public half the gateway holds.
type Guard struct {
	publicKey ed25519.PublicKey
	// requestsPerAccount limits what one account may send, from however many addresses
	requestsPerAccount *keyedLimiter
}

func newGuard(publicKey ed25519.PublicKey, requestsPerAccount *keyedLimiter) Guard {
	return Guard{publicKey: publicKey, requestsPerAccount: requestsPerAccount}
}

// RequireUser lets in anyone with a valid access token, an admin included.
func (guard Guard) RequireUser(next http.HandlerFunc) http.HandlerFunc {
	return guard.require(false, next)
}

// RequireAdmin lets in only an admin.
func (guard Guard) RequireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return guard.require(true, next)
}

func (guard Guard) require(adminOnly bool, next http.HandlerFunc) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		caller, reason := guard.callerOf(request)
		if reason != "" {
			writer.Header().Set("WWW-Authenticate", "Bearer")
			problem := newProblem(http.StatusUnauthorized, "sign in or refresh the access token")
			problem.Reason = reason
			writeProblem(writer, problem)
			return
		}
		markCaller(writer, caller) // also when the caller is refused below, which is worth a line in the log
		// only a valid token counts, so that nobody can use up the limit of an account by writing its id
		if allowed, retryAfter := guard.requestsPerAccount.allow(strconv.FormatInt(caller.UserID, 10)); !allowed {
			writeRateLimited(writer, retryAfter)
			return
		}
		if adminOnly && caller.Role != RoleAdmin {
			writeProblem(writer, newProblem(http.StatusForbidden, "only an admin may do this"))
			return
		}
		next(writer, request.WithContext(context.WithValue(request.Context(), callerContextKey{}, caller)))
	}
}

// accessTokenClaims are the claims auth puts in an access token.
type accessTokenClaims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

// callerOf reads the caller from the access token of the request. reason is empty when the token
// is good, and otherwise says what is wrong with it.
func (guard Guard) callerOf(request *http.Request) (caller Caller, reason string) {
	scheme, accessToken, found := strings.Cut(request.Header.Get("Authorization"), " ")
	if !found || !strings.EqualFold(scheme, "Bearer") || accessToken == "" {
		return Caller{}, reasonInvalidToken
	}

	// only EdDSA is accepted, whatever algorithm the token names, and the expiry is required
	parser := jwt.NewParser(jwt.WithValidMethods([]string{jwt.SigningMethodEdDSA.Alg()}), jwt.WithExpirationRequired())
	var claims accessTokenClaims
	_, err := parser.ParseWithClaims(accessToken, &claims, func(*jwt.Token) (any, error) { return guard.publicKey, nil })
	if errors.Is(err, jwt.ErrTokenExpired) && !errors.Is(err, jwt.ErrTokenSignatureInvalid) {
		return Caller{}, reasonTokenExpired
	}
	if err != nil {
		return Caller{}, reasonInvalidToken
	}

	userID, err := strconv.ParseInt(claims.Subject, 10, 64)
	role := Role(claims.Role)
	if err != nil || userID < 1 || (role != RoleUser && role != RoleAdmin) {
		return Caller{}, reasonInvalidToken
	}
	return Caller{UserID: userID, Role: role}, ""
}
