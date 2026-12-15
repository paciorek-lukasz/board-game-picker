package httpapi_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/paciorek-lukasz/board-game-picker/services/gateway/internal/transport/httpapi"
)

// logRecorder collects what the gateway logs; the server writes from its own goroutines.
type logRecorder struct {
	mutex  sync.Mutex
	output bytes.Buffer
}

func (recorder *logRecorder) Write(line []byte) (int, error) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	return recorder.output.Write(line)
}

func (recorder *logRecorder) logger(level slog.Level) *slog.Logger {
	return slog.New(slog.NewJSONHandler(recorder, &slog.HandlerOptions{Level: level}))
}

func (recorder *logRecorder) entries(t *testing.T) []map[string]any {
	t.Helper()
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	var entries []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(recorder.output.String()), "\n") {
		if line == "" {
			continue
		}
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		entries = append(entries, entry)
	}
	return entries
}

func TestEveryRequestIsLoggedOnceWithItsRequestID(t *testing.T) {
	logs := &logRecorder{}
	gateway := startGateway(t, httpapi.Options{Logger: logs.logger(slog.LevelInfo)})

	response := sendRequest(t, http.MethodGet, gateway.URL+"/v1/nothing?token=secret-value")

	requestID := response.Header.Get("X-Request-Id")
	if requestID == "" {
		t.Fatal("the answer has no X-Request-Id")
	}
	entries := logs.entries(t)
	if len(entries) != 1 {
		t.Fatalf("log lines = %d, want 1: %v", len(entries), entries)
	}
	entry := entries[0]
	for field, want := range map[string]any{
		"request_id": requestID, "method": "GET", "path": "/v1/nothing", "status": float64(404), "level": "INFO",
	} {
		if entry[field] != want {
			t.Errorf("log %s = %v, want %v", field, entry[field], want)
		}
	}
	if _, found := entry["duration"]; !found {
		t.Error("the log line has no duration")
	}
}

func TestRequestIDsDiffer(t *testing.T) {
	gateway := startGateway(t, httpapi.Options{})

	firstRequestID := sendRequest(t, http.MethodGet, gateway.URL+"/v1/nothing").Header.Get("X-Request-Id")
	secondRequestID := sendRequest(t, http.MethodGet, gateway.URL+"/v1/nothing").Header.Get("X-Request-Id")

	if firstRequestID == secondRequestID {
		t.Errorf("two requests got the same X-Request-Id %q", firstRequestID)
	}
}

func TestHealthChecksAreLoggedOnlyAtDebug(t *testing.T) {
	logs := &logRecorder{}
	gateway := startGateway(t, httpapi.Options{Logger: logs.logger(slog.LevelInfo)})

	sendRequest(t, http.MethodGet, gateway.URL+"/healthz")
	sendRequest(t, http.MethodGet, gateway.URL+"/readyz")

	if entries := logs.entries(t); len(entries) != 0 {
		t.Errorf("health checks were logged above debug: %v", entries)
	}
}
