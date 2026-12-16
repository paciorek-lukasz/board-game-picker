package httpapi_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authpb "github.com/paciorek-lukasz/board-game-picker/proto/auth"
	"github.com/paciorek-lukasz/board-game-picker/services/gateway/internal/transport/httpapi"
)

const (
	someAccessToken       = "access.token.value"
	someRefreshToken      = "refresh-token-value-0123456789"
	someAccessTokenExpiry = "2026-12-16T12:15:00Z"
)

func tokensOfTheFakeAuth() *authpb.TokenPair {
	return &authpb.TokenPair{
		AccessToken: someAccessToken, AccessTokenExpiresAt: someAccessTokenExpiry, RefreshToken: someRefreshToken,
	}
}

// startGatewayWithAuth serves a gateway that talks to the given fake auth service; secureCookie
// is on, as by default.
func startGatewayWithAuth(t *testing.T, fake *fakeAuth, options httpapi.Options) *httptest.Server {
	t.Helper()
	options.Auth = connectToFakeAuth(t, fake, quickUpstreamSettings())
	options.SecureCookie = true
	return startGateway(t, options)
}

func postJSON(t *testing.T, url, body string) *http.Response {
	t.Helper()
	response, err := http.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { response.Body.Close() })
	return response
}

// refreshTokenCookie returns the Set-Cookie of the refresh token, nil when the answer has none.
func refreshTokenCookie(response *http.Response) *http.Cookie {
	for _, cookie := range response.Cookies() {
		if cookie.Name == "refresh_token" {
			return cookie
		}
	}
	return nil
}

func TestLoginAnswersWithTheAccessTokenAndKeepsTheRefreshTokenInACookie(t *testing.T) {
	var received *authpb.LoginRequest
	fake := &fakeAuth{OnLogin: func(request *authpb.LoginRequest) (*authpb.LoginResponse, error) {
		received = request
		return &authpb.LoginResponse{UserId: 42, Tokens: tokensOfTheFakeAuth()}, nil
	}}
	gateway := startGatewayWithAuth(t, fake, httpapi.Options{})

	response := postJSON(t, gateway.URL+"/v1/auth/login", `{"username":"demo.collector","password":"a long password"}`)

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	body, _ := io.ReadAll(response.Body)
	var got map[string]any
	decodeJSONBytes(t, body, &got)
	want := map[string]any{"user_id": float64(42), "access_token": someAccessToken, "access_token_expires_at": someAccessTokenExpiry}
	if len(got) != len(want) || got["user_id"] != want["user_id"] || got["access_token"] != want["access_token"] ||
		got["access_token_expires_at"] != want["access_token_expires_at"] {
		t.Errorf("body = %v, want %v", got, want)
	}
	if strings.Contains(string(body), someRefreshToken) {
		t.Error("the refresh token is in the body of the answer")
	}
	if received.GetUsername() != "demo.collector" || received.GetPassword() != "a long password" {
		t.Errorf("auth got %v, want the username and the password of the request", received)
	}

	cookie := refreshTokenCookie(response)
	if cookie == nil {
		t.Fatal("the answer has no refresh token cookie")
	}
	if cookie.Value != someRefreshToken || cookie.Path != "/v1/auth" || cookie.MaxAge != 7*24*60*60 ||
		!cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode {
		t.Errorf("cookie = %+v, want the token, path /v1/auth, 7 days, HttpOnly, Secure and SameSite=Strict", cookie)
	}
}

func TestCookieIsNotMarkedSecureWhenTheGatewayIsToldSo(t *testing.T) {
	fake := &fakeAuth{OnLogin: func(*authpb.LoginRequest) (*authpb.LoginResponse, error) {
		return &authpb.LoginResponse{UserId: 1, Tokens: tokensOfTheFakeAuth()}, nil
	}}
	gatewayWithoutSecureCookie := startGateway(t, httpapi.Options{
		Auth: connectToFakeAuth(t, fake, quickUpstreamSettings()), SecureCookie: false,
	})

	cookie := refreshTokenCookie(postJSON(t, gatewayWithoutSecureCookie.URL+"/v1/auth/login", `{"username":"a","password":"b"}`))

	if cookie == nil || cookie.Secure {
		t.Errorf("cookie = %+v, want one that is not Secure", cookie)
	}
}

func TestRegisterAnswersCreatedWithTheTokensOfTheNewAccount(t *testing.T) {
	var received *authpb.RegisterRequest
	fake := &fakeAuth{OnRegister: func(request *authpb.RegisterRequest) (*authpb.RegisterResponse, error) {
		received = request
		return &authpb.RegisterResponse{UserId: 77, Tokens: tokensOfTheFakeAuth()}, nil
	}}
	gateway := startGatewayWithAuth(t, fake, httpapi.Options{})

	response := postJSON(t, gateway.URL+"/v1/auth/register", `{"username":"new.player","password":"a long password","display_name":"New Player"}`)

	if response.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201", response.StatusCode)
	}
	var got map[string]any
	decodeJSONBody(t, response, &got)
	if got["user_id"] != float64(77) || got["access_token"] != someAccessToken {
		t.Errorf("body = %v, want the user id and the access token", got)
	}
	if received.GetUsername() != "new.player" || received.GetPassword() != "a long password" || received.GetDisplayName() != "New Player" {
		t.Errorf("auth got %v, want what the request said", received)
	}
	if cookie := refreshTokenCookie(response); cookie == nil || cookie.Value != someRefreshToken {
		t.Errorf("cookie = %+v, want one with the refresh token", cookie)
	}
}

func TestRefusedLoginSetsNoCookie(t *testing.T) {
	testCases := []struct {
		name       string
		code       codes.Code
		wantStatus int
	}{
		{"wrong password", codes.Unauthenticated, http.StatusUnauthorized},
		{"archived account", codes.PermissionDenied, http.StatusForbidden},
		{"users service down", codes.Unavailable, http.StatusServiceUnavailable},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			fake := &fakeAuth{OnLogin: func(*authpb.LoginRequest) (*authpb.LoginResponse, error) {
				return nil, status.Error(testCase.code, "refused")
			}}
			gateway := startGatewayWithAuth(t, fake, httpapi.Options{})

			response := postJSON(t, gateway.URL+"/v1/auth/login", `{"username":"a","password":"b"}`)

			if response.StatusCode != testCase.wantStatus {
				t.Errorf("status = %d, want %d", response.StatusCode, testCase.wantStatus)
			}
			if cookie := refreshTokenCookie(response); cookie != nil {
				t.Errorf("a refused login set the cookie %+v", cookie)
			}
		})
	}
}

func TestPasswordsAndTokensAreNeverLogged(t *testing.T) {
	logs := &logRecorder{}
	fake := &fakeAuth{
		OnLogin: func(*authpb.LoginRequest) (*authpb.LoginResponse, error) {
			return &authpb.LoginResponse{UserId: 1, Tokens: tokensOfTheFakeAuth()}, nil
		},
		OnRegister: func(*authpb.RegisterRequest) (*authpb.RegisterResponse, error) {
			return nil, status.Error(codes.InvalidArgument, "password: too short")
		},
	}
	gateway := startGatewayWithAuth(t, fake, httpapi.Options{Logger: logs.logger(slog.LevelDebug)})

	postJSON(t, gateway.URL+"/v1/auth/login", `{"username":"a","password":"secret-password-1"}`)
	postJSON(t, gateway.URL+"/v1/auth/register", `{"username":"b","password":"secret-password-2"}`)

	logged := strings.Builder{}
	for _, entry := range logs.entries(t) {
		for _, value := range entry {
			logged.WriteString(strings.ToLower(logValueAsText(value)) + "\n")
		}
	}
	for _, secret := range []string{"secret-password-1", "secret-password-2", someAccessToken, someRefreshToken} {
		if strings.Contains(logged.String(), strings.ToLower(secret)) {
			t.Errorf("the log contains %q", secret)
		}
	}
}

// postWithRefreshTokenCookie sends a body-less POST with the cookie of a signed-in browser;
// an empty cookieValue sends no cookie.
func postWithRefreshTokenCookie(t *testing.T, url, cookieValue string) *http.Response {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if cookieValue != "" {
		request.AddCookie(&http.Cookie{Name: "refresh_token", Value: cookieValue})
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { response.Body.Close() })
	return response
}

func expectCookieCleared(t *testing.T, response *http.Response) {
	t.Helper()
	cookie := refreshTokenCookie(response)
	if cookie == nil || cookie.Value != "" || cookie.MaxAge >= 0 || cookie.Path != "/v1/auth" {
		t.Errorf("cookie = %+v, want one that deletes the refresh token cookie of the path /v1/auth", cookie)
	}
}

func TestRefreshExchangesTheCookieForNewTokens(t *testing.T) {
	var receivedToken string
	fake := &fakeAuth{OnRefresh: func(request *authpb.RefreshRequest) (*authpb.RefreshResponse, error) {
		receivedToken = request.GetRefreshToken()
		return &authpb.RefreshResponse{Tokens: &authpb.TokenPair{
			AccessToken: "new.access.token", AccessTokenExpiresAt: someAccessTokenExpiry, RefreshToken: "new-refresh-token",
		}}, nil
	}}
	gateway := startGatewayWithAuth(t, fake, httpapi.Options{})

	response := postWithRefreshTokenCookie(t, gateway.URL+"/v1/auth/refresh", someRefreshToken)

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	if receivedToken != someRefreshToken {
		t.Errorf("auth got the token %q, want the one of the cookie", receivedToken)
	}
	var got map[string]any
	decodeJSONBody(t, response, &got)
	if got["access_token"] != "new.access.token" || got["access_token_expires_at"] != someAccessTokenExpiry || len(got) != 2 {
		t.Errorf("body = %v, want only the new access token and its expiry", got)
	}
	if cookie := refreshTokenCookie(response); cookie == nil || cookie.Value != "new-refresh-token" {
		t.Errorf("cookie = %+v, want one with the new refresh token", cookie)
	}
}

func TestRefreshWithoutTheCookieIsUnauthorizedWithoutAskingAuth(t *testing.T) {
	fake := &fakeAuth{}
	gateway := startGatewayWithAuth(t, fake, httpapi.Options{})

	response := postWithRefreshTokenCookie(t, gateway.URL+"/v1/auth/refresh", "")

	if response.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", response.StatusCode)
	}
	if fake.Calls.Load() != 0 {
		t.Error("auth was asked to refresh without a token")
	}
}

func TestRefreshOfATokenThatAuthRefusesDeletesTheCookie(t *testing.T) {
	fake := &fakeAuth{OnRefresh: func(*authpb.RefreshRequest) (*authpb.RefreshResponse, error) {
		return nil, status.Error(codes.Unauthenticated, "the token has been used")
	}}
	gateway := startGatewayWithAuth(t, fake, httpapi.Options{})

	response := postWithRefreshTokenCookie(t, gateway.URL+"/v1/auth/refresh", someRefreshToken)

	if response.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", response.StatusCode)
	}
	expectCookieCleared(t, response)
}

func TestRefreshThatFailsForOtherReasonsKeepsTheCookie(t *testing.T) {
	fake := &fakeAuth{OnRefresh: func(*authpb.RefreshRequest) (*authpb.RefreshResponse, error) {
		return nil, status.Error(codes.Unavailable, "users is down")
	}}
	gateway := startGatewayWithAuth(t, fake, httpapi.Options{})

	response := postWithRefreshTokenCookie(t, gateway.URL+"/v1/auth/refresh", someRefreshToken)

	// the token was not used (auth says so), so the client may try again
	if response.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", response.StatusCode)
	}
	if cookie := refreshTokenCookie(response); cookie != nil {
		t.Errorf("the cookie was changed: %+v", cookie)
	}
}

func TestLogoutEndsTheSessionAndDeletesTheCookie(t *testing.T) {
	var receivedToken string
	fake := &fakeAuth{OnLogout: func(request *authpb.LogoutRequest) (*authpb.LogoutResponse, error) {
		receivedToken = request.GetRefreshToken()
		return &authpb.LogoutResponse{}, nil
	}}
	gateway := startGatewayWithAuth(t, fake, httpapi.Options{})

	response := postWithRefreshTokenCookie(t, gateway.URL+"/v1/auth/logout", someRefreshToken)

	if response.StatusCode != http.StatusNoContent {
		t.Errorf("status = %d, want 204", response.StatusCode)
	}
	if receivedToken != someRefreshToken {
		t.Errorf("auth got the token %q, want the one of the cookie", receivedToken)
	}
	expectCookieCleared(t, response)
}

func TestLogoutWithoutTheCookieSucceedsWithoutAskingAuth(t *testing.T) {
	fake := &fakeAuth{}
	gateway := startGatewayWithAuth(t, fake, httpapi.Options{})

	response := postWithRefreshTokenCookie(t, gateway.URL+"/v1/auth/logout", "")

	if response.StatusCode != http.StatusNoContent {
		t.Errorf("status = %d, want 204", response.StatusCode)
	}
	if fake.Calls.Load() != 0 {
		t.Error("auth was asked to log out without a token")
	}
}

func TestLogoutDeletesTheCookieEvenWhenAuthCannotEndTheSession(t *testing.T) {
	fake := &fakeAuth{OnLogout: func(*authpb.LogoutRequest) (*authpb.LogoutResponse, error) {
		return nil, status.Error(codes.Unavailable, "down")
	}}
	gateway := startGatewayWithAuth(t, fake, httpapi.Options{})

	response := postWithRefreshTokenCookie(t, gateway.URL+"/v1/auth/logout", someRefreshToken)

	// the user wanted to leave: the browser forgets the token, and the session dies by itself
	// when the token expires; the client is told that auth did not answer
	if response.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", response.StatusCode)
	}
	expectCookieCleared(t, response)
}

func sendLoginWithContentType(t *testing.T, gatewayURL, contentType, body string) *http.Response {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, gatewayURL+"/v1/auth/login", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { response.Body.Close() })
	return response
}

func TestBodyThatIsNotAcceptableIsRejectedWithoutAskingAuth(t *testing.T) {
	validLogin := `{"username":"a","password":"b"}`
	testCases := []struct {
		name        string
		contentType string
		body        string
		wantStatus  int
		wantField   string // the field the answer complains about, if any
	}{
		{"no content type", "", validLogin, http.StatusUnsupportedMediaType, ""},
		{"form content type", "application/x-www-form-urlencoded", "username=a&password=b", http.StatusUnsupportedMediaType, ""},
		{"json with a charset", "application/json; charset=utf-8", validLogin, http.StatusOK, ""},
		{"body over 16 KiB", "application/json", `{"username":"` + strings.Repeat("a", 17*1024) + `"}`, http.StatusRequestEntityTooLarge, ""},
		{"empty body", "application/json", "", http.StatusBadRequest, ""},
		{"broken json", "application/json", `{"username":`, http.StatusBadRequest, ""},
		{"unknown field", "application/json", `{"username":"a","password":"b","raiting":8}`, http.StatusBadRequest, "raiting"},
		{"field of a wrong type", "application/json", `{"username":5,"password":"b"}`, http.StatusBadRequest, "username"},
		{"data after the json", "application/json", validLogin + `{"x":1}`, http.StatusBadRequest, ""},
		{"json that is not an object", "application/json", `["a","b"]`, http.StatusBadRequest, ""},
		{"json null", "application/json", `null`, http.StatusBadRequest, ""},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			fake := &fakeAuth{OnLogin: func(*authpb.LoginRequest) (*authpb.LoginResponse, error) {
				return &authpb.LoginResponse{UserId: 1, Tokens: tokensOfTheFakeAuth()}, nil
			}}
			gateway := startGatewayWithAuth(t, fake, httpapi.Options{})

			response := sendLoginWithContentType(t, gateway.URL, testCase.contentType, testCase.body)

			if response.StatusCode != testCase.wantStatus {
				t.Fatalf("status = %d, want %d", response.StatusCode, testCase.wantStatus)
			}
			if testCase.wantStatus == http.StatusOK {
				return
			}
			if fake.Calls.Load() != 0 {
				t.Error("auth was asked with a body that is not acceptable")
			}
			if testCase.wantField != "" {
				problem := readProblem(t, response)
				if len(problem.Errors) != 1 || problem.Errors[0].Field != testCase.wantField {
					t.Errorf("errors = %+v, want one error about the field %s", problem.Errors, testCase.wantField)
				}
			}
		})
	}
}

func TestAnswerOfAuthWithoutTokensIsABadGatewayAndSetsNoCookie(t *testing.T) {
	fake := &fakeAuth{
		OnLogin: func(*authpb.LoginRequest) (*authpb.LoginResponse, error) {
			return &authpb.LoginResponse{UserId: 1}, nil
		},
		OnRefresh: func(*authpb.RefreshRequest) (*authpb.RefreshResponse, error) {
			return &authpb.RefreshResponse{Tokens: &authpb.TokenPair{AccessToken: someAccessToken}}, nil
		},
	}
	gateway := startGatewayWithAuth(t, fake, httpapi.Options{})

	login := postJSON(t, gateway.URL+"/v1/auth/login", `{"username":"a","password":"b"}`)
	refresh := postWithRefreshTokenCookie(t, gateway.URL+"/v1/auth/refresh", someRefreshToken)

	for name, response := range map[string]*http.Response{"login": login, "refresh": refresh} {
		if response.StatusCode != http.StatusBadGateway {
			t.Errorf("%s: status = %d, want 502", name, response.StatusCode)
		}
		if cookie := refreshTokenCookie(response); cookie != nil {
			t.Errorf("%s: set the cookie %+v", name, cookie)
		}
	}
}
