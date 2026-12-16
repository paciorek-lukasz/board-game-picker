package httpapi_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/paciorek-lukasz/board-game-picker/services/gateway/internal/transport/httpapi"
)

// tokenIssuer signs the access tokens of the tests the way auth does, with the jwt library and a
// key of its own, independently of the code that checks them.
type tokenIssuer struct {
	privateKey ed25519.PrivateKey
	PublicKey  ed25519.PublicKey
}

func newTokenIssuer(t *testing.T) tokenIssuer {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return tokenIssuer{privateKey: privateKey, PublicKey: publicKey}
}

// validClaims are the claims auth puts in an access token, valid for another 10 minutes.
func validClaims(subject, role string) jwt.MapClaims {
	return jwt.MapClaims{
		"sub": subject, "role": role,
		"iat": time.Now().Add(-5 * time.Minute).Unix(), "exp": time.Now().Add(10 * time.Minute).Unix(),
	}
}

func (issuer tokenIssuer) sign(t *testing.T, claims jwt.MapClaims) string {
	t.Helper()
	signed, err := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims).SignedString(issuer.privateKey)
	if err != nil {
		t.Fatal(err)
	}
	return signed
}

// startGatewayWithGuardedRoutes serves a gateway with two routes that need a signed-in user and
// an admin; both answer with who the gateway took the caller for.
func startGatewayWithGuardedRoutes(t *testing.T, issuer tokenIssuer) *httptest.Server {
	t.Helper()
	answerWithCaller := func(writer http.ResponseWriter, request *http.Request) {
		caller, ok := httpapi.CallerOf(request.Context())
		if !ok {
			http.Error(writer, "no caller", http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(writer).Encode(map[string]any{"user_id": caller.UserID, "role": string(caller.Role)})
	}
	return startGateway(t, httpapi.Options{
		AccessTokenPublicKey: issuer.PublicKey,
		RegisterRoutes: func(routes *http.ServeMux, guard httpapi.Guard) {
			routes.HandleFunc("GET /for-users", guard.RequireUser(answerWithCaller))
			routes.HandleFunc("GET /for-admins", guard.RequireAdmin(answerWithCaller))
		},
	})
}

func getWithAuthorization(t *testing.T, url, authorization string) *http.Response {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if authorization != "" {
		request.Header.Set("Authorization", authorization)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { response.Body.Close() })
	return response
}

func TestSignedInUserIsLetInAndKnownByTheTokenAlone(t *testing.T) {
	issuer := newTokenIssuer(t)
	gateway := startGatewayWithGuardedRoutes(t, issuer)

	response := getWithAuthorization(t, gateway.URL+"/for-users", "Bearer "+issuer.sign(t, validClaims("42", "user")))

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	var got map[string]any
	decodeJSONBody(t, response, &got)
	if got["user_id"] != float64(42) || got["role"] != "user" {
		t.Errorf("caller = %v, want user 42 with the role user", got)
	}
}

func TestAdminIsLetInToTheRoutesOfUsersAndAdmins(t *testing.T) {
	issuer := newTokenIssuer(t)
	gateway := startGatewayWithGuardedRoutes(t, issuer)
	adminToken := "Bearer " + issuer.sign(t, validClaims("1", "admin"))

	for _, path := range []string{"/for-users", "/for-admins"} {
		if status := getWithAuthorization(t, gateway.URL+path, adminToken).StatusCode; status != http.StatusOK {
			t.Errorf("GET %s as admin: status = %d, want 200", path, status)
		}
	}
}

func TestUserIsForbiddenOnTheRoutesOfAdmins(t *testing.T) {
	issuer := newTokenIssuer(t)
	gateway := startGatewayWithGuardedRoutes(t, issuer)

	response := getWithAuthorization(t, gateway.URL+"/for-admins", "Bearer "+issuer.sign(t, validClaims("42", "user")))

	if response.StatusCode != http.StatusForbidden {
		t.Errorf("status = %d, want 403", response.StatusCode)
	}
}

func TestTokenThatIsNotValidIsUnauthorizedAndTellsWhy(t *testing.T) {
	issuer := newTokenIssuer(t)
	strangerKey := newTokenIssuer(t)
	gateway := startGatewayWithGuardedRoutes(t, issuer)

	expired := validClaims("42", "user")
	expired["exp"] = time.Now().Add(-time.Minute).Unix()
	withoutExpiry := validClaims("42", "user")
	delete(withoutExpiry, "exp")

	// a token signed with a secret derived from the public key, the classic attack on checkers that
	// trust the algorithm named in the token
	notYetValid := validClaims("42", "user")
	notYetValid["nbf"] = time.Now().Add(time.Hour).Unix()

	hmacToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, validClaims("1", "admin")).SignedString([]byte(issuer.PublicKey))
	if err != nil {
		t.Fatal(err)
	}
	unsignedToken, err := jwt.NewWithClaims(jwt.SigningMethodNone, validClaims("1", "admin")).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}

	testCases := []struct {
		name          string
		authorization string
		wantReason    string
	}{
		{"no header", "", "INVALID_TOKEN"},
		{"another scheme", "Basic dXNlcjpwYXNz", "INVALID_TOKEN"},
		{"bearer without a token", "Bearer ", "INVALID_TOKEN"},
		{"garbage", "Bearer not.a.token", "INVALID_TOKEN"},
		{"signed with another key", "Bearer " + strangerKey.sign(t, validClaims("42", "user")), "INVALID_TOKEN"},
		{"signed with HMAC and the public key", "Bearer " + hmacToken, "INVALID_TOKEN"},
		{"not signed at all", "Bearer " + unsignedToken, "INVALID_TOKEN"},
		{"without an expiry", "Bearer " + issuer.sign(t, withoutExpiry), "INVALID_TOKEN"},
		{"subject that is not a number", "Bearer " + issuer.sign(t, validClaims("forty-two", "user")), "INVALID_TOKEN"},
		{"subject of zero", "Bearer " + issuer.sign(t, validClaims("0", "user")), "INVALID_TOKEN"},
		{"unknown role", "Bearer " + issuer.sign(t, validClaims("42", "superuser")), "INVALID_TOKEN"},
		{"no role", "Bearer " + issuer.sign(t, validClaims("42", "")), "INVALID_TOKEN"},
		{"not valid yet", "Bearer " + issuer.sign(t, notYetValid), "INVALID_TOKEN"},
		{"expired", "Bearer " + issuer.sign(t, expired), "TOKEN_EXPIRED"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			response := getWithAuthorization(t, gateway.URL+"/for-users", testCase.authorization)

			if response.StatusCode != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", response.StatusCode)
			}
			if got := response.Header.Get("WWW-Authenticate"); got != "Bearer" {
				t.Errorf("WWW-Authenticate = %q, want Bearer", got)
			}
			if got := readProblem(t, response).Reason; got != testCase.wantReason {
				t.Errorf("reason = %q, want %q", got, testCase.wantReason)
			}
		})
	}
}

func TestGuardedRouteIsNotReachedWithoutAToken(t *testing.T) {
	issuer := newTokenIssuer(t)
	reached := false
	gateway := startGateway(t, httpapi.Options{
		AccessTokenPublicKey: issuer.PublicKey,
		RegisterRoutes: func(routes *http.ServeMux, guard httpapi.Guard) {
			routes.HandleFunc("GET /secret", guard.RequireUser(func(http.ResponseWriter, *http.Request) { reached = true }))
		},
	})

	getWithAuthorization(t, gateway.URL+"/secret", "")

	if reached {
		t.Error("the handler of a guarded route ran for a caller without a token")
	}
}
