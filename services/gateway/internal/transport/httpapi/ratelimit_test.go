package httpapi_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	authpb "github.com/paciorek-lukasz/board-game-picker/proto/auth"
	catalogpb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
	"github.com/paciorek-lukasz/board-game-picker/services/gateway/internal/transport/httpapi"
)

// manualClock is the time of the gateway in a test: it moves only when the test says so.
type manualClock struct {
	mutex   sync.Mutex
	current time.Time
}

func newManualClock() *manualClock {
	return &manualClock{current: time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)}
}

func (clock *manualClock) Now() time.Time {
	clock.mutex.Lock()
	defer clock.mutex.Unlock()
	return clock.current
}

func (clock *manualClock) Advance(duration time.Duration) {
	clock.mutex.Lock()
	defer clock.mutex.Unlock()
	clock.current = clock.current.Add(duration)
}

// theLocalProxy is the network the test client connects from, which the tests make the proxy that
// is trusted to tell who the client is.
var theLocalProxy = netip.MustParsePrefix("127.0.0.0/8")

// sendFrom sends a request that says, in X-Forwarded-For, which address it comes from.
func sendFrom(t *testing.T, method, url, forwardedFor, accessToken, body string) *http.Response {
	t.Helper()
	var requestBody io.Reader
	if body != "" {
		requestBody = strings.NewReader(body)
	}
	request, err := http.NewRequest(method, url, requestBody)
	if err != nil {
		t.Fatal(err)
	}
	if forwardedFor != "" {
		request.Header.Set("X-Forwarded-For", forwardedFor)
	}
	if accessToken != "" {
		request.Header.Set("Authorization", "Bearer "+accessToken)
	}
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { response.Body.Close() })
	return response
}

const someLoginBody = `{"username":"a","password":"b"}`

func startGatewayForRateLimits(t *testing.T, limits httpapi.RateLimits, trustedProxies []netip.Prefix, extra func(*httpapi.Options)) (*httptest.Server, *manualClock, *fakeAuth) {
	t.Helper()
	clock := newManualClock()
	auth := &fakeAuth{
		OnLogin: func(*authpb.LoginRequest) (*authpb.LoginResponse, error) {
			return &authpb.LoginResponse{UserId: 1, Tokens: tokensOfTheFakeAuth()}, nil
		},
		OnRegister: func(*authpb.RegisterRequest) (*authpb.RegisterResponse, error) {
			return &authpb.RegisterResponse{UserId: 1, Tokens: tokensOfTheFakeAuth()}, nil
		},
	}
	catalog := &fakeCatalog{OnGetGameAttributes: func() (*catalogpb.GetGameAttributesResponse, error) {
		return &catalogpb.GetGameAttributesResponse{}, nil
	}}
	options := httpapi.Options{
		RateLimits: limits, TrustedProxies: trustedProxies, Now: clock.Now,
		Auth:    connectToFakeAuth(t, auth, quickUpstreamSettings()),
		Catalog: connectToFakeCatalog(t, catalog, quickUpstreamSettings()),
	}
	if extra != nil {
		extra(&options)
	}
	return startGateway(t, options), clock, auth
}

func TestLoginsFromOneAddressAreLimitedAndTheLimitRecoversWithTime(t *testing.T) {
	gateway, clock, auth := startGatewayForRateLimits(t,
		httpapi.RateLimits{LoginPerMinutePerIP: 3, RequestsPerMinutePerIP: 1000, RequestsPerMinutePerAccount: 1000, MaxTrackedKeys: 100}, nil, nil)

	for attempt := 1; attempt <= 3; attempt++ {
		if status := postJSON(t, gateway.URL+"/v1/auth/login", someLoginBody).StatusCode; status != http.StatusOK {
			t.Fatalf("login %d: status = %d, want 200", attempt, status)
		}
	}
	refused := postJSON(t, gateway.URL+"/v1/auth/login", someLoginBody)

	if refused.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("fourth login: status = %d, want 429", refused.StatusCode)
	}
	if got := refused.Header.Get("Retry-After"); got != "20" {
		t.Errorf("Retry-After = %q, want 20 (3 a minute is one every 20 seconds)", got)
	}
	if got := readProblem(t, refused).Reason; got != "RATE_LIMITED" {
		t.Errorf("reason = %q, want RATE_LIMITED", got)
	}
	if auth.Calls.Load() != 3 {
		t.Errorf("auth got %d calls, want 3 (the refused login must not reach it)", auth.Calls.Load())
	}

	clock.Advance(20 * time.Second)
	if status := postJSON(t, gateway.URL+"/v1/auth/login", someLoginBody).StatusCode; status != http.StatusOK {
		t.Errorf("login after the wait: status = %d, want 200", status)
	}
}

func TestRegistrationsShareTheLoginLimitAndOtherRoutesDoNot(t *testing.T) {
	gateway, _, _ := startGatewayForRateLimits(t,
		httpapi.RateLimits{LoginPerMinutePerIP: 2, RequestsPerMinutePerIP: 1000, RequestsPerMinutePerAccount: 1000, MaxTrackedKeys: 100}, nil, nil)

	postJSON(t, gateway.URL+"/v1/auth/login", someLoginBody)
	postJSON(t, gateway.URL+"/v1/auth/register", `{"username":"a","password":"a long password"}`)

	if status := postJSON(t, gateway.URL+"/v1/auth/register", `{"username":"b","password":"a long password"}`).StatusCode; status != http.StatusTooManyRequests {
		t.Errorf("third sign-in attempt: status = %d, want 429", status)
	}
	if status := sendFrom(t, http.MethodGet, gateway.URL+"/v1/game-attributes", "", "", "").StatusCode; status != http.StatusOK {
		t.Errorf("another route after the logins ran out: status = %d, want 200", status)
	}
	if status := sendFrom(t, http.MethodPost, gateway.URL+"/v1/auth/logout", "", "", "").StatusCode; status != http.StatusNoContent {
		t.Errorf("logout after the logins ran out: status = %d, want 204 (it has the general limit)", status)
	}
}

func TestOtherRoutesHaveTheGeneralLimitPerAddressAndHealthChecksHaveNone(t *testing.T) {
	gateway, _, _ := startGatewayForRateLimits(t,
		httpapi.RateLimits{LoginPerMinutePerIP: 1000, RequestsPerMinutePerIP: 5, RequestsPerMinutePerAccount: 1000, MaxTrackedKeys: 100}, nil, nil)

	for attempt := 1; attempt <= 5; attempt++ {
		if status := sendFrom(t, http.MethodGet, gateway.URL+"/v1/game-attributes", "", "", "").StatusCode; status != http.StatusOK {
			t.Fatalf("request %d: status = %d, want 200", attempt, status)
		}
	}
	refused := sendFrom(t, http.MethodGet, gateway.URL+"/v1/game-attributes", "", "", "")

	if refused.StatusCode != http.StatusTooManyRequests {
		t.Errorf("sixth request: status = %d, want 429", refused.StatusCode)
	}
	if got := refused.Header.Get("Retry-After"); got != "12" {
		t.Errorf("Retry-After = %q, want 12 (5 a minute is one every 12 seconds)", got)
	}
	for range 20 {
		for _, path := range []string{"/healthz", "/readyz"} {
			if status := sendFrom(t, http.MethodGet, gateway.URL+path, "", "", "").StatusCode; status != http.StatusOK {
				t.Fatalf("GET %s on a client that ran out of requests: status = %d, want 200", path, status)
			}
		}
	}
}

func TestAddressesAreToldApartByTheProxyOnlyWhenItIsTrusted(t *testing.T) {
	limits := httpapi.RateLimits{LoginPerMinutePerIP: 1, RequestsPerMinutePerIP: 1000, RequestsPerMinutePerAccount: 1000, MaxTrackedKeys: 100}
	login := func(t *testing.T, gatewayURL, forwardedFor string) int {
		return sendFrom(t, http.MethodPost, gatewayURL+"/v1/auth/login", forwardedFor, "", someLoginBody).StatusCode
	}

	t.Run("trusted proxy: every client address has its own limit", func(t *testing.T) {
		gateway, _, _ := startGatewayForRateLimits(t, limits, []netip.Prefix{theLocalProxy}, nil)

		first, second, firstAgain := login(t, gateway.URL, "203.0.113.7"), login(t, gateway.URL, "203.0.113.8"), login(t, gateway.URL, "203.0.113.7")

		if first != http.StatusOK || second != http.StatusOK || firstAgain != http.StatusTooManyRequests {
			t.Errorf("statuses = %d, %d, %d, want 200, 200, 429", first, second, firstAgain)
		}
	})

	t.Run("trusted proxy: the address the client made up is ignored", func(t *testing.T) {
		gateway, _, _ := startGatewayForRateLimits(t, limits, []netip.Prefix{theLocalProxy}, nil)

		// the proxy appends the real address of the client at the end; what stands before it is the client's claim
		first := login(t, gateway.URL, "1.1.1.1, 203.0.113.7")
		second := login(t, gateway.URL, "2.2.2.2, 203.0.113.7")

		if first != http.StatusOK || second != http.StatusTooManyRequests {
			t.Errorf("statuses = %d, %d, want 200, 429 (the same client behind both)", first, second)
		}
	})

	t.Run("trusted proxy: a chain of trusted proxies is skipped", func(t *testing.T) {
		gateway, _, _ := startGatewayForRateLimits(t, limits, []netip.Prefix{theLocalProxy, netip.MustParsePrefix("10.0.0.0/8")}, nil)

		first := login(t, gateway.URL, "203.0.113.7, 10.1.2.3")
		second := login(t, gateway.URL, "203.0.113.7, 10.9.9.9")

		if first != http.StatusOK || second != http.StatusTooManyRequests {
			t.Errorf("statuses = %d, %d, want 200, 429", first, second)
		}
	})

	t.Run("no trusted proxy: the header is ignored", func(t *testing.T) {
		gateway, _, _ := startGatewayForRateLimits(t, limits, nil, nil)

		first, second := login(t, gateway.URL, "203.0.113.7"), login(t, gateway.URL, "203.0.113.8")

		if first != http.StatusOK || second != http.StatusTooManyRequests {
			t.Errorf("statuses = %d, %d, want 200, 429 (a client cannot get a limit of its own by writing an address)", first, second)
		}
	})

	t.Run("trusted proxy but a header that is not an address: the address of the connection counts", func(t *testing.T) {
		gateway, _, _ := startGatewayForRateLimits(t, limits, []netip.Prefix{theLocalProxy}, nil)

		first, second := login(t, gateway.URL, "not-an-address"), login(t, gateway.URL, "also-not")

		if first != http.StatusOK || second != http.StatusTooManyRequests {
			t.Errorf("statuses = %d, %d, want 200, 429", first, second)
		}
	})
}

func TestSignedInAccountHasItsOwnLimitWhateverTheAddress(t *testing.T) {
	issuer := newTokenIssuer(t)
	gateway, _, _ := startGatewayForRateLimits(t,
		httpapi.RateLimits{LoginPerMinutePerIP: 1000, RequestsPerMinutePerIP: 1000, RequestsPerMinutePerAccount: 2, MaxTrackedKeys: 100},
		[]netip.Prefix{theLocalProxy}, func(options *httpapi.Options) {
			options.AccessTokenPublicKey = issuer.PublicKey
			options.Users = connectToFakeUsers(t, &fakeUsers{OnGetUser: ownUserOf}, quickUpstreamSettings())
		})
	collector, newbie := issuer.sign(t, validClaims("7", "user")), issuer.sign(t, validClaims("8", "user"))

	first := sendFrom(t, http.MethodGet, gateway.URL+"/v1/me", "203.0.113.1", collector, "").StatusCode
	second := sendFrom(t, http.MethodGet, gateway.URL+"/v1/me", "203.0.113.2", collector, "").StatusCode
	third := sendFrom(t, http.MethodGet, gateway.URL+"/v1/me", "203.0.113.3", collector, "")
	otherAccount := sendFrom(t, http.MethodGet, gateway.URL+"/v1/me", "203.0.113.3", newbie, "").StatusCode

	if first != http.StatusOK || second != http.StatusOK || third.StatusCode != http.StatusTooManyRequests {
		t.Errorf("statuses of one account = %d, %d, %d, want 200, 200, 429", first, second, third.StatusCode)
	}
	if got := readProblem(t, third).Reason; got != "RATE_LIMITED" {
		t.Errorf("reason = %q, want RATE_LIMITED", got)
	}
	if otherAccount != http.StatusOK {
		t.Errorf("another account: status = %d, want 200", otherAccount)
	}
}

func TestRequestsWithoutAValidTokenDoNotUseUpTheLimitOfAnAccount(t *testing.T) {
	issuer := newTokenIssuer(t)
	gateway, _, _ := startGatewayForRateLimits(t,
		httpapi.RateLimits{LoginPerMinutePerIP: 1000, RequestsPerMinutePerIP: 1000, RequestsPerMinutePerAccount: 1, MaxTrackedKeys: 100},
		nil, func(options *httpapi.Options) {
			options.AccessTokenPublicKey = issuer.PublicKey
			options.Users = connectToFakeUsers(t, &fakeUsers{OnGetUser: ownUserOf}, quickUpstreamSettings())
		})
	forgery := newTokenIssuer(t).sign(t, validClaims("7", "user"))

	for range 3 {
		sendFrom(t, http.MethodGet, gateway.URL+"/v1/me", "", forgery, "")
	}

	if status := sendFrom(t, http.MethodGet, gateway.URL+"/v1/me", "", issuer.sign(t, validClaims("7", "user")), "").StatusCode; status != http.StatusOK {
		t.Errorf("the real token after forged ones: status = %d, want 200", status)
	}
}

func TestTableOfAddressesIsBoundedAndForgetsClientsThatWentAway(t *testing.T) {
	gateway, clock, _ := startGatewayForRateLimits(t,
		httpapi.RateLimits{LoginPerMinutePerIP: 1000, RequestsPerMinutePerIP: 1000, RequestsPerMinutePerAccount: 1000, MaxTrackedKeys: 2},
		[]netip.Prefix{theLocalProxy}, nil)
	get := func(address string) int {
		return sendFrom(t, http.MethodGet, gateway.URL+"/v1/game-attributes", address, "", "").StatusCode
	}

	first, second, third, firstAgain := get("203.0.113.1"), get("203.0.113.2"), get("203.0.113.3"), get("203.0.113.1")

	if first != http.StatusOK || second != http.StatusOK || firstAgain != http.StatusOK {
		t.Errorf("clients that fit in the table: statuses %d, %d, %d, want 200", first, second, firstAgain)
	}
	if third != http.StatusTooManyRequests {
		t.Errorf("a third address with the table full: status = %d, want 429", third)
	}

	clock.Advance(11 * time.Minute)
	if status := get("203.0.113.3"); status != http.StatusOK {
		t.Errorf("a new address after the others were idle for 11 minutes: status = %d, want 200", status)
	}
}

func TestRefusalsOfTheRateLimitAreLoggedOnlyAtDebugAndDoNotReachTheServices(t *testing.T) {
	logs := &logRecorder{}
	gateway, _, auth := startGatewayForRateLimits(t,
		httpapi.RateLimits{LoginPerMinutePerIP: 1, RequestsPerMinutePerIP: 1000, RequestsPerMinutePerAccount: 1000, MaxTrackedKeys: 100},
		nil, func(options *httpapi.Options) { options.Logger = logs.logger(slog.LevelInfo) })
	postJSON(t, gateway.URL+"/v1/auth/login", someLoginBody)
	logsBefore := len(logs.entries(t))

	for range 5 {
		postJSON(t, gateway.URL+"/v1/auth/login", someLoginBody)
	}

	if got := len(logs.entries(t)) - logsBefore; got != 0 {
		t.Errorf("refusals logged above debug: %d lines", got)
	}
	if auth.Calls.Load() != 1 {
		t.Errorf("auth got %d calls, want 1", auth.Calls.Load())
	}
}

func TestForwardedForWrittenOnSeveralLinesIsReadAsOneList(t *testing.T) {
	gateway, _, _ := startGatewayForRateLimits(t,
		httpapi.RateLimits{LoginPerMinutePerIP: 1, RequestsPerMinutePerIP: 1000, RequestsPerMinutePerAccount: 1000, MaxTrackedKeys: 100},
		[]netip.Prefix{theLocalProxy}, nil)
	loginWithTwoLines := func(clientsClaim string) int {
		request, err := http.NewRequest(http.MethodPost, gateway.URL+"/v1/auth/login", strings.NewReader(someLoginBody))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		// the client wrote the first line, the proxy added the second with the address it saw
		request.Header.Add("X-Forwarded-For", clientsClaim)
		request.Header.Add("X-Forwarded-For", "203.0.113.7")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		return response.StatusCode
	}

	first, second := loginWithTwoLines("1.1.1.1"), loginWithTwoLines("2.2.2.2")

	if first != http.StatusOK || second != http.StatusTooManyRequests {
		t.Errorf("statuses = %d, %d, want 200, 429 (the same client behind both)", first, second)
	}
}

func TestIPv6ClientsAreToldApartBySubnetNotByAddress(t *testing.T) {
	gateway, _, _ := startGatewayForRateLimits(t,
		httpapi.RateLimits{LoginPerMinutePerIP: 1, RequestsPerMinutePerIP: 1000, RequestsPerMinutePerAccount: 1000, MaxTrackedKeys: 100},
		[]netip.Prefix{theLocalProxy}, nil)
	login := func(address string) int {
		return sendFrom(t, http.MethodPost, gateway.URL+"/v1/auth/login", address, "", someLoginBody).StatusCode
	}

	first := login("2001:db8:1:1::1")
	sameSubnet := login("2001:db8:1:1:aaaa:bbbb:cccc:dddd") // a client owns a whole /64 and can use any address in it
	otherSubnet := login("2001:db8:1:2::1")
	withZone := login("fe80::1%eth0")
	withOtherZone := login("fe80::1%eth1")

	if first != http.StatusOK || sameSubnet != http.StatusTooManyRequests || otherSubnet != http.StatusOK {
		t.Errorf("statuses = %d, %d, %d, want 200, 429, 200", first, sameSubnet, otherSubnet)
	}
	if withZone != http.StatusOK || withOtherZone != http.StatusTooManyRequests {
		t.Errorf("one host under two zone names: statuses = %d, %d, want 200, 429", withZone, withOtherZone)
	}
}

func TestClientsAreToldHowLongToWaitWhenTheTableIsFull(t *testing.T) {
	gateway, clock, _ := startGatewayForRateLimits(t,
		httpapi.RateLimits{LoginPerMinutePerIP: 1000, RequestsPerMinutePerIP: 1000, RequestsPerMinutePerAccount: 1000, MaxTrackedKeys: 1},
		[]netip.Prefix{theLocalProxy}, nil)
	get := func(address string) *http.Response {
		return sendFrom(t, http.MethodGet, gateway.URL+"/v1/game-attributes", address, "", "")
	}
	get("203.0.113.1")

	refused := get("203.0.113.2")
	clock.Advance(4 * time.Minute)
	refusedLater := get("203.0.113.2")

	if got := refused.Header.Get("Retry-After"); got != "600" {
		t.Errorf("Retry-After right away = %q, want 600 (the known client is forgotten in 10 minutes)", got)
	}
	if got := refusedLater.Header.Get("Retry-After"); got != "360" {
		t.Errorf("Retry-After after 4 minutes = %q, want 360", got)
	}
}
