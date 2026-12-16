package httpapi_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	catalogpb "github.com/paciorek-lukasz/board-game-picker/proto/catalog"
	"github.com/paciorek-lukasz/board-game-picker/services/gateway/internal/transport/httpapi"
)

// startGatewayWhereGetGameFails serves a gateway whose catalog answers every GetGame with err.
func startGatewayWhereGetGameFails(t *testing.T, err error, options httpapi.Options) *httptest.Server {
	t.Helper()
	catalog := &fakeCatalog{OnGetGame: func(*catalogpb.GetGameRequest) (*catalogpb.GetGameResponse, error) { return nil, err }}
	options.Catalog = connectToFakeCatalog(t, catalog, quickUpstreamSettings())
	return startGateway(t, options)
}

func TestFailureOfAServiceIsAnsweredWithTheMatchingStatus(t *testing.T) {
	testCases := []struct {
		name           string
		code           codes.Code
		wantStatus     int
		wantRetryAfter string
	}{
		{"unauthenticated", codes.Unauthenticated, http.StatusUnauthorized, ""},
		{"permission denied", codes.PermissionDenied, http.StatusForbidden, ""},
		{"not found", codes.NotFound, http.StatusNotFound, ""},
		{"already exists", codes.AlreadyExists, http.StatusConflict, ""},
		{"failed precondition", codes.FailedPrecondition, http.StatusConflict, ""},
		{"busy", codes.ResourceExhausted, http.StatusTooManyRequests, "1"},
		{"unavailable", codes.Unavailable, http.StatusServiceUnavailable, "5"},
		{"deadline exceeded", codes.DeadlineExceeded, http.StatusGatewayTimeout, ""},
		{"internal", codes.Internal, http.StatusInternalServerError, ""},
		{"unknown", codes.Unknown, http.StatusInternalServerError, ""},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			gateway := startGatewayWhereGetGameFails(t, status.Error(testCase.code, "message of the service"), httpapi.Options{})

			response := sendRequest(t, http.MethodGet, gateway.URL+"/v1/games/1")

			if response.StatusCode != testCase.wantStatus {
				t.Errorf("status = %d, want %d", response.StatusCode, testCase.wantStatus)
			}
			if got := response.Header.Get("Retry-After"); got != testCase.wantRetryAfter {
				t.Errorf("Retry-After = %q, want %q", got, testCase.wantRetryAfter)
			}
		})
	}
}

func TestMessageOfAClientErrorIsPassedOnAndOfAServerErrorIsNot(t *testing.T) {
	clientError := startGatewayWhereGetGameFails(t, status.Error(codes.NotFound, "game 1 does not exist"), httpapi.Options{})
	serverError := startGatewayWhereGetGameFails(t, status.Error(codes.Internal, "pq: password authentication failed"), httpapi.Options{})

	if got := readProblem(t, sendRequest(t, http.MethodGet, clientError.URL+"/v1/games/1")).Detail; got != "game 1 does not exist" {
		t.Errorf("detail of a client error = %q, want the message of the service", got)
	}
	if got := readProblem(t, sendRequest(t, http.MethodGet, serverError.URL+"/v1/games/1")).Detail; got != "" {
		t.Errorf("detail of a server error = %q, want none", got)
	}
}

func TestFieldViolationsOfAServiceBecomeFieldErrors(t *testing.T) {
	invalidArgument, err := status.New(codes.InvalidArgument, "invalid request").WithDetails(&errdetails.BadRequest{
		FieldViolations: []*errdetails.BadRequest_FieldViolation{
			{Field: "min_players", Description: "must be at least 1"},
			{Field: "mechanics[0]", Description: "unknown mechanic"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	gateway := startGatewayWhereGetGameFails(t, invalidArgument.Err(), httpapi.Options{})

	response := sendRequest(t, http.MethodGet, gateway.URL+"/v1/games/1")

	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", response.StatusCode)
	}
	problem := readProblem(t, response)
	if len(problem.Errors) != 2 || problem.Errors[0].Field != "min_players" || problem.Errors[0].Message != "must be at least 1" ||
		problem.Errors[1].Field != "mechanics[0]" {
		t.Errorf("errors = %+v, want the two violations of the service", problem.Errors)
	}
}

func TestReasonOfAServiceIsPassedOn(t *testing.T) {
	notEnoughRatings, err := status.New(codes.FailedPrecondition, "fewer than 3 liked games").WithDetails(
		&errdetails.ErrorInfo{Reason: "NOT_ENOUGH_RATINGS"})
	if err != nil {
		t.Fatal(err)
	}
	gateway := startGatewayWhereGetGameFails(t, notEnoughRatings.Err(), httpapi.Options{})

	problem := readProblem(t, sendRequest(t, http.MethodGet, gateway.URL+"/v1/games/1"))

	if problem.Reason != "NOT_ENOUGH_RATINGS" {
		t.Errorf("reason = %q, want NOT_ENOUGH_RATINGS", problem.Reason)
	}
}

func TestFailureOfAServiceIsLoggedWithItsCause(t *testing.T) {
	logs := &logRecorder{}
	gateway := startGatewayWhereGetGameFails(t, status.Error(codes.Internal, "pq: password authentication failed"),
		httpapi.Options{Logger: logs.logger(slog.LevelInfo)})

	sendRequest(t, http.MethodGet, gateway.URL+"/v1/games/1")

	entries := logs.entries(t)
	if len(entries) != 1 {
		t.Fatalf("log lines = %d, want 1: %v", len(entries), entries)
	}
	if cause, _ := entries[0]["error"].(string); !strings.Contains(cause, "password authentication failed") {
		t.Errorf("log error = %v, want the cause of the failure", entries[0]["error"])
	}
}
