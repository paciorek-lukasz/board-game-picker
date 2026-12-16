package httpapi_test

import (
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/paciorek-lukasz/board-game-picker/services/gateway/internal/transport/httpapi"
)

// startBusyGateway serves a gateway with one place in flight that a request to /slow already
// holds. The returned function lets that request finish.
func startBusyGateway(t *testing.T, logger *slog.Logger) (gatewayURL string, finishSlowRequest func() int) {
	t.Helper()
	slowStarted, mayFinish := make(chan struct{}), make(chan struct{})
	gateway := startGateway(t, httpapi.Options{
		Logger:      logger,
		MaxInFlight: 1,
		RegisterRoutes: func(routes *http.ServeMux, _ httpapi.Guard) {
			routes.HandleFunc("GET /slow", func(http.ResponseWriter, *http.Request) {
				close(slowStarted)
				<-mayFinish
			})
		},
	})

	slowStatus := make(chan int, 1)
	go func() {
		response, err := http.Get(gateway.URL + "/slow")
		if err != nil {
			slowStatus <- 0
			return
		}
		response.Body.Close()
		slowStatus <- response.StatusCode
	}()
	<-slowStarted

	slowRequestFinished := false
	finishOnce := func() int {
		if slowRequestFinished {
			return 0
		}
		slowRequestFinished = true
		close(mayFinish)
		return <-slowStatus
	}
	t.Cleanup(func() { finishOnce() }) // the server cannot close while the request is running
	return gateway.URL, finishOnce
}

func TestRequestOverTheInFlightLimitIsRejectedAtOnce(t *testing.T) {
	gatewayURL, finishSlowRequest := startBusyGateway(t, nil)

	response := sendRequest(t, http.MethodGet, gatewayURL+"/v1/nothing")

	if got := response.Header.Get("Retry-After"); got != "1" {
		t.Errorf("Retry-After = %q, want 1", got)
	}
	expectProblem(t, response, http.StatusServiceUnavailable, "Service Unavailable")

	if status := finishSlowRequest(); status != http.StatusOK {
		t.Errorf("the request in flight ended with %d, want 200", status)
	}
	if status := sendRequest(t, http.MethodGet, gatewayURL+"/v1/nothing").StatusCode; status != http.StatusNotFound {
		t.Errorf("status after the place was freed = %d, want 404", status)
	}
}

func TestHealthChecksAreNotCountedInTheInFlightLimit(t *testing.T) {
	gatewayURL, _ := startBusyGateway(t, nil)

	for _, path := range []string{"/healthz", "/readyz"} {
		if status := sendRequest(t, http.MethodGet, gatewayURL+path).StatusCode; status != http.StatusOK {
			t.Errorf("GET %s on a busy gateway: status = %d, want 200", path, status)
		}
	}
}

func TestRejectionsOfABusyGatewayAreLoggedOnlyAtDebug(t *testing.T) {
	logs := &logRecorder{}
	gatewayURL, _ := startBusyGateway(t, logs.logger(slog.LevelInfo))

	sendRequest(t, http.MethodGet, gatewayURL+"/v1/nothing")

	if entries := logs.entries(t); len(entries) != 0 {
		t.Errorf("the rejection was logged above debug: %v", entries)
	}
}

func TestUnavailableAnswerOfARouteIsLoggedAsAnError(t *testing.T) {
	logs := &logRecorder{}
	gateway := startGateway(t, httpapi.Options{
		Logger: logs.logger(slog.LevelInfo),
		RegisterRoutes: func(routes *http.ServeMux, _ httpapi.Guard) {
			routes.HandleFunc("GET /down", func(writer http.ResponseWriter, _ *http.Request) {
				writer.WriteHeader(http.StatusServiceUnavailable)
			})
		},
	})

	sendRequest(t, http.MethodGet, gateway.URL+"/down")

	entries := logs.entries(t)
	if len(entries) != 1 || entries[0]["level"] != "ERROR" {
		t.Errorf("log = %v, want one ERROR line", entries)
	}
}

func TestPanicInARouteAnswersInternalServerError(t *testing.T) {
	logs := &logRecorder{}
	gateway := startGateway(t, httpapi.Options{
		Logger: logs.logger(slog.LevelInfo),
		RegisterRoutes: func(routes *http.ServeMux, _ httpapi.Guard) {
			routes.HandleFunc("GET /broken", func(http.ResponseWriter, *http.Request) {
				panic("broken route")
			})
		},
	})

	expectProblem(t, sendRequest(t, http.MethodGet, gateway.URL+"/broken"), http.StatusInternalServerError, "Internal Server Error")

	var logged []string
	for _, entry := range logs.entries(t) {
		logged = append(logged, entry["msg"].(string))
	}
	if got, want := strings.Join(logged, ", "), "panic in http handler, http request"; got != want {
		t.Errorf("log messages = %q, want %q", got, want)
	}
}
