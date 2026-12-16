package httpapi_test

import (
	"log/slog"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	catalogpb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
	"github.com/paciorek-lukasz/board-game-picker/services/gateway/internal/transport/httpapi"
)

func gameNamed(name string) *catalogpb.GetGameResponse {
	return &catalogpb.GetGameResponse{Game: &catalogpb.Game{Id: 1, Name: name}}
}

func TestReadIsRepeatedWhenTheServiceIsBusy(t *testing.T) {
	var attempts atomic.Int32
	catalog := &fakeCatalog{OnGetGame: func(*catalogpb.GetGameRequest) (*catalogpb.GetGameResponse, error) {
		if attempts.Add(1) <= 2 {
			return nil, status.Error(codes.ResourceExhausted, "busy")
		}
		return gameNamed("Azul"), nil
	}}
	gateway := startGateway(t, httpapi.Options{Catalog: connectToFakeCatalog(t, catalog, quickUpstreamSettings())})

	response := sendRequest(t, http.MethodGet, gateway.URL+"/v1/games/1")

	if response.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", response.StatusCode)
	}
	if got := catalog.Calls.Load(); got != 3 {
		t.Errorf("calls = %d, want 3", got)
	}
}

func TestBusyServiceIsAskedThreeTimesAtMostAndThenTheClientIsToldToRetry(t *testing.T) {
	catalog := &fakeCatalog{OnGetGame: func(*catalogpb.GetGameRequest) (*catalogpb.GetGameResponse, error) {
		return nil, status.Error(codes.ResourceExhausted, "busy")
	}}
	gateway := startGateway(t, httpapi.Options{Catalog: connectToFakeCatalog(t, catalog, quickUpstreamSettings())})

	response := sendRequest(t, http.MethodGet, gateway.URL+"/v1/games/1")

	if response.StatusCode != http.StatusTooManyRequests {
		t.Errorf("status = %d, want 429", response.StatusCode)
	}
	if got := catalog.Calls.Load(); got != 3 {
		t.Errorf("calls = %d, want 3", got)
	}
}

func TestReadIsNotRepeatedAfterOtherFailures(t *testing.T) {
	for _, code := range []codes.Code{codes.Unavailable, codes.NotFound, codes.Internal} {
		t.Run(code.String(), func(t *testing.T) {
			catalog := &fakeCatalog{OnGetGame: func(*catalogpb.GetGameRequest) (*catalogpb.GetGameResponse, error) {
				return nil, status.Error(code, "failed")
			}}
			gateway := startGateway(t, httpapi.Options{Catalog: connectToFakeCatalog(t, catalog, quickUpstreamSettings())})

			sendRequest(t, http.MethodGet, gateway.URL+"/v1/games/1")

			if got := catalog.Calls.Load(); got != 1 {
				t.Errorf("calls = %d, want 1", got)
			}
		})
	}
}

func TestSlowServiceIsGivenUpAfterTheCallTimeout(t *testing.T) {
	catalog := &fakeCatalog{OnGetGame: func(*catalogpb.GetGameRequest) (*catalogpb.GetGameResponse, error) {
		time.Sleep(time.Second)
		return gameNamed("Azul"), nil
	}}
	settings := quickUpstreamSettings()
	settings.CallTimeout = 50 * time.Millisecond
	gateway := startGateway(t, httpapi.Options{Catalog: connectToFakeCatalog(t, catalog, settings)})

	started := time.Now()
	response := sendRequest(t, http.MethodGet, gateway.URL+"/v1/games/1")

	if response.StatusCode != http.StatusGatewayTimeout {
		t.Errorf("status = %d, want 504", response.StatusCode)
	}
	if elapsed := time.Since(started); elapsed > 500*time.Millisecond {
		t.Errorf("the answer took %s, want about the call timeout of 50ms", elapsed)
	}
}

func TestSlowRequestIsGivenUpAfterTheRequestTimeout(t *testing.T) {
	catalog := &fakeCatalog{OnGetGame: func(*catalogpb.GetGameRequest) (*catalogpb.GetGameResponse, error) {
		time.Sleep(time.Second)
		return gameNamed("Azul"), nil
	}}
	gateway := startGateway(t, httpapi.Options{
		Catalog:        connectToFakeCatalog(t, catalog, quickUpstreamSettings()),
		RequestTimeout: 50 * time.Millisecond,
	})

	started := time.Now()
	response := sendRequest(t, http.MethodGet, gateway.URL+"/v1/games/1")

	if response.StatusCode != http.StatusGatewayTimeout {
		t.Errorf("status = %d, want 504", response.StatusCode)
	}
	if elapsed := time.Since(started); elapsed > 500*time.Millisecond {
		t.Errorf("the answer took %s, want about the request timeout of 50ms", elapsed)
	}
}

// failUntilBreakerOpens sends requests to a catalog that is down until the breaker stops them
// from reaching it, and returns the number of calls the catalog got.
func failUntilBreakerOpens(t *testing.T, gatewayURL string, catalog *fakeCatalog) int32 {
	t.Helper()
	for range 10 {
		sendRequest(t, http.MethodGet, gatewayURL+"/v1/games/1")
	}
	return catalog.Calls.Load()
}

func TestBreakerOpensWhenAServiceKeepsBeingUnavailable(t *testing.T) {
	catalog := &fakeCatalog{OnGetGame: func(*catalogpb.GetGameRequest) (*catalogpb.GetGameResponse, error) {
		return nil, status.Error(codes.Unavailable, "down")
	}}
	gateway := startGateway(t, httpapi.Options{Catalog: connectToFakeCatalog(t, catalog, quickUpstreamSettings())})

	callsThatReachedTheCatalog := failUntilBreakerOpens(t, gateway.URL, catalog)

	if callsThatReachedTheCatalog != 5 {
		t.Errorf("calls that reached the catalog = %d, want 5 (the minimum of requests of the breaker)", callsThatReachedTheCatalog)
	}
	response := sendRequest(t, http.MethodGet, gateway.URL+"/v1/games/1")
	if response.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("status with the breaker open = %d, want 503", response.StatusCode)
	}
	if got := response.Header.Get("Retry-After"); got != "30" {
		t.Errorf("Retry-After with the breaker open = %q, want 30 (the time it stays open)", got)
	}
}

func TestBreakerDoesNotOpenOnFailuresThatSayNothingAboutTheServiceHealth(t *testing.T) {
	for _, code := range []codes.Code{codes.NotFound, codes.InvalidArgument, codes.ResourceExhausted} {
		t.Run(code.String(), func(t *testing.T) {
			catalog := &fakeCatalog{OnGetGame: func(*catalogpb.GetGameRequest) (*catalogpb.GetGameResponse, error) {
				return nil, status.Error(code, "refused")
			}}
			settings := quickUpstreamSettings()
			gateway := startGateway(t, httpapi.Options{Catalog: connectToFakeCatalog(t, catalog, settings)})

			sendRequestsToGetGame(t, gateway.URL, 10)

			// ResourceExhausted is repeated by the client, so it reaches the catalog 3 times per request
			wantCalls := int32(10)
			if code == codes.ResourceExhausted {
				wantCalls = 30
			}
			if got := catalog.Calls.Load(); got != wantCalls {
				t.Errorf("calls that reached the catalog = %d, want all %d", got, wantCalls)
			}
		})
	}
}

func sendRequestsToGetGame(t *testing.T, gatewayURL string, count int) {
	t.Helper()
	for range count {
		sendRequest(t, http.MethodGet, gatewayURL+"/v1/games/1")
	}
}

func TestBreakerDoesNotOpenWhenTheRequestRunsOutOfTime(t *testing.T) {
	catalog := &fakeCatalog{OnGetGame: func(*catalogpb.GetGameRequest) (*catalogpb.GetGameResponse, error) {
		time.Sleep(300 * time.Millisecond)
		return gameNamed("Azul"), nil
	}}
	gateway := startGateway(t, httpapi.Options{
		Catalog:        connectToFakeCatalog(t, catalog, quickUpstreamSettings()),
		RequestTimeout: 30 * time.Millisecond,
	})

	sendRequestsToGetGame(t, gateway.URL, 8)

	// the catalog is slow only for a client that has no patience: that says nothing about its health
	deadline := time.Now().Add(3 * time.Second)
	for catalog.Calls.Load() < 8 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := catalog.Calls.Load(); got != 8 {
		t.Errorf("calls that reached the catalog = %d, want all 8 (the breaker must stay closed)", got)
	}
}

func TestClientThatLeavesIsLoggedAsAClientErrorNotAServerError(t *testing.T) {
	logs := &logRecorder{}
	catalog := &fakeCatalog{OnGetGame: func(*catalogpb.GetGameRequest) (*catalogpb.GetGameResponse, error) {
		time.Sleep(300 * time.Millisecond)
		return gameNamed("Azul"), nil
	}}
	gateway := startGateway(t, httpapi.Options{
		Logger:  logs.logger(slog.LevelInfo),
		Catalog: connectToFakeCatalog(t, catalog, quickUpstreamSettings()),
	})
	impatientClient := &http.Client{Timeout: 50 * time.Millisecond}

	if _, err := impatientClient.Get(gateway.URL + "/v1/games/1"); err == nil {
		t.Fatal("the client got an answer, want it to give up")
	}

	deadline := time.Now().Add(3 * time.Second)
	for len(logs.entries(t)) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	entries := logs.entries(t)
	if len(entries) != 1 || entries[0]["status"] != float64(499) || entries[0]["level"] != "INFO" {
		t.Errorf("log = %v, want one INFO line with status 499", entries)
	}
}
