package httpapi_test

import (
	"io"
	"log/slog"
	"net/http"
	"testing"

	"github.com/paciorek-lukasz/board-game-picker/services/gateway/internal/transport/httpapi"
)

func TestUncleanPathIsRedirectedToTheCleanOne(t *testing.T) {
	gateway := startGateway(t, httpapi.Options{})
	clientNotFollowingRedirects := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	response, err := clientNotFollowingRedirects.Get(gateway.URL + "//nothing")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusTemporaryRedirect {
		t.Errorf("status = %d, want 307", response.StatusCode)
	}
	if got := response.Header.Get("Location"); got != "/nothing" {
		t.Errorf("Location = %q, want /nothing", got)
	}
}

func TestPanicAfterTheAnswerStartedDropsTheConnectionAndIsLogged(t *testing.T) {
	logs := &logRecorder{}
	gateway := startGateway(t, httpapi.Options{
		Logger: logs.logger(slog.LevelInfo),
		RegisterRoutes: func(routes *http.ServeMux, _ httpapi.Guard) {
			routes.HandleFunc("GET /half", func(writer http.ResponseWriter, _ *http.Request) {
				_, _ = writer.Write([]byte(`{"half":`))
				panic("broken after writing")
			})
		},
	})

	response, err := http.Get(gateway.URL + "/half")
	if err == nil {
		body, readErr := io.ReadAll(response.Body)
		response.Body.Close()
		if readErr == nil {
			t.Fatalf("the client got a complete answer %d %q, want a broken one", response.StatusCode, body)
		}
	}

	levels := map[any]any{}
	for _, entry := range logs.entries(t) {
		levels[entry["msg"]] = entry["level"]
	}
	for _, message := range []string{"panic in http handler", "http request"} {
		if levels[message] != "ERROR" {
			t.Errorf("log %q level = %v, want ERROR (all: %v)", message, levels[message], levels)
		}
	}
}
