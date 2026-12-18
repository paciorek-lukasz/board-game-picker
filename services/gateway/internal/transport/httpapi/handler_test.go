package httpapi_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/paciorek-lukasz/board-game-picker/services/gateway/internal/transport/httpapi"
)

// startGateway serves the gateway with the given options; unset options get test defaults.
func startGateway(t *testing.T, options httpapi.Options) *httptest.Server {
	t.Helper()
	if options.Logger == nil {
		options.Logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	if options.MaxInFlight == 0 {
		options.MaxInFlight = 10
	}
	if options.RateLimits == (httpapi.RateLimits{}) {
		// out of the way of every test that is not about limits
		options.RateLimits = httpapi.RateLimits{
			LoginPerMinutePerIP: 1_000_000, RequestsPerMinutePerIP: 1_000_000, RequestsPerMinutePerAccount: 1_000_000, MaxTrackedKeys: 10_000,
		}
	}
	if options.RequestTimeout == 0 {
		options.RequestTimeout = 5 * time.Second
	}
	server := httptest.NewServer(httpapi.NewHandler(options))
	t.Cleanup(server.Close)
	return server
}

func sendRequest(t *testing.T, method, url string) *http.Response {
	t.Helper()
	request, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { response.Body.Close() })
	return response
}

func TestHealthEndpointsAnswerOK(t *testing.T) {
	gateway := startGateway(t, httpapi.Options{})

	for _, path := range []string{"/healthz", "/readyz"} {
		response := sendRequest(t, http.MethodGet, gateway.URL+path)
		if response.StatusCode != http.StatusOK {
			t.Errorf("GET %s: status = %d, want 200", path, response.StatusCode)
		}
	}
}

// problemBody is the part of an RFC 9457 answer the tests look at.
type problemBody struct {
	Title  string `json:"title"`
	Status int    `json:"status"`
}

func expectProblem(t *testing.T, response *http.Response, wantStatus int, wantTitle string) {
	t.Helper()
	if response.StatusCode != wantStatus {
		t.Errorf("status = %d, want %d", response.StatusCode, wantStatus)
	}
	if got := response.Header.Get("Content-Type"); got != "application/problem+json" {
		t.Errorf("Content-Type = %q, want application/problem+json", got)
	}
	var got problemBody
	if err := json.NewDecoder(response.Body).Decode(&got); err != nil {
		t.Fatalf("decode problem: %v", err)
	}
	if want := (problemBody{Title: wantTitle, Status: wantStatus}); got != want {
		t.Errorf("problem = %+v, want %+v", got, want)
	}
}

func TestUnknownPathAnswersNotFoundProblem(t *testing.T) {
	gateway := startGateway(t, httpapi.Options{})

	expectProblem(t, sendRequest(t, http.MethodGet, gateway.URL+"/v1/nothing"), http.StatusNotFound, "Not Found")
}

func TestWrongMethodAnswersProblemWithAllowedMethods(t *testing.T) {
	gateway := startGateway(t, httpapi.Options{})

	response := sendRequest(t, http.MethodPost, gateway.URL+"/healthz")

	if got := response.Header.Get("Allow"); got != "GET, HEAD" {
		t.Errorf("Allow = %q, want %q", got, "GET, HEAD")
	}
	expectProblem(t, response, http.StatusMethodNotAllowed, "Method Not Allowed")
}
