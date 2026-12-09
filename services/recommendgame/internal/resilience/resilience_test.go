package resilience

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/sony/gobreaker/v2"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestIsOutage(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "no error", err: nil, want: false},
		{name: "service unavailable", err: status.Error(codes.Unavailable, "down"), want: true},
		{name: "no answer in time", err: status.Error(codes.DeadlineExceeded, "slow"), want: true},
		{name: "open circuit breaker", err: gobreaker.ErrOpenState, want: true},
		{name: "half-open breaker refusing a call", err: gobreaker.ErrTooManyRequests, want: true},
		{name: "wrapped open circuit breaker", err: errors.Join(errors.New("context"), gobreaker.ErrOpenState), want: true},
		{name: "not found is an answer", err: status.Error(codes.NotFound, "no"), want: false},
		{name: "rejected request is an answer", err: status.Error(codes.InvalidArgument, "bad"), want: false},
		{name: "internal error is not an outage", err: status.Error(codes.Internal, "bug"), want: false},
		{name: "plain error", err: errors.New("boom"), want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsOutage(tt.err); got != tt.want {
				t.Errorf("IsOutage(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}

func TestIsSuccessfulCall(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "no error", err: nil, want: true},
		{name: "not found is an answer", err: status.Error(codes.NotFound, "no"), want: true},
		{name: "mistake of the caller", err: status.Error(codes.InvalidArgument, "bad"), want: true},
		{name: "caller gave up", err: status.Error(codes.Canceled, "canceled"), want: true},
		{name: "service unavailable", err: status.Error(codes.Unavailable, "down"), want: false},
		{name: "no answer in time", err: status.Error(codes.DeadlineExceeded, "slow"), want: false},
		{name: "internal error", err: status.Error(codes.Internal, "bug"), want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsSuccessfulCall(tt.err); got != tt.want {
				t.Errorf("IsSuccessfulCall(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}

func testBreaker(t *testing.T, logs *bytes.Buffer) *gobreaker.CircuitBreaker[string] {
	t.Helper()

	return NewBreaker[string]("catalog", BreakerSettings{
		MinRequests:  3,
		FailureRatio: 0.5,
		Window:       time.Minute,
		OpenTimeout:  100 * time.Millisecond,
	}, slog.New(slog.NewJSONHandler(logs, nil)))
}

func callThatFails(breaker *gobreaker.CircuitBreaker[string]) error {
	_, err := breaker.Execute(func() (string, error) { return "", status.Error(codes.Unavailable, "down") })
	return err
}

func TestBreaker_OpensAfterRepeatedFailuresAndFailsFast(t *testing.T) {
	var logs bytes.Buffer
	breaker := testBreaker(t, &logs)

	for range 3 {
		if err := callThatFails(breaker); status.Code(err) != codes.Unavailable {
			t.Fatalf("err = %v, want the failure of the call", err)
		}
	}

	reached := false
	_, err := breaker.Execute(func() (string, error) { reached = true; return "ok", nil })

	if !errors.Is(err, gobreaker.ErrOpenState) {
		t.Errorf("err = %v, want ErrOpenState", err)
	}
	if reached {
		t.Error("the call went through an open breaker")
	}
}

func TestBreaker_AnswersAndCallerMistakesDoNotOpenIt(t *testing.T) {
	var logs bytes.Buffer
	breaker := testBreaker(t, &logs)

	for range 10 {
		_, _ = breaker.Execute(func() (string, error) { return "", status.Error(codes.NotFound, "no") })
		_, _ = breaker.Execute(func() (string, error) { return "", status.Error(codes.InvalidArgument, "bad") })
	}

	if got := breaker.State(); got != gobreaker.StateClosed {
		t.Errorf("state = %v, want closed", got)
	}
}

func TestBreaker_ClosesAgainWhenTheServiceRecovers(t *testing.T) {
	var logs bytes.Buffer
	breaker := testBreaker(t, &logs)
	for range 3 {
		_ = callThatFails(breaker)
	}

	time.Sleep(150 * time.Millisecond) // longer than OpenTimeout

	got, err := breaker.Execute(func() (string, error) { return "recovered", nil })

	if err != nil || got != "recovered" {
		t.Fatalf("got (%q, %v), want a trial call to go through", got, err)
	}
	if state := breaker.State(); state != gobreaker.StateClosed {
		t.Errorf("state = %v, want closed after a successful trial call", state)
	}
}

func TestBreaker_StateChangesAreLogged(t *testing.T) {
	var logs bytes.Buffer
	breaker := testBreaker(t, &logs)

	for range 3 {
		_ = callThatFails(breaker)
	}

	var entry map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(bytes.SplitN(logs.Bytes(), []byte("\n"), 2)[0]), &entry); err != nil {
		t.Fatalf("no log line for the state change: %v (logs: %q)", err, logs.String())
	}
	if entry["level"] != "WARN" || entry["name"] != "catalog" || entry["from"] != "closed" || entry["to"] != "open" ||
		!strings.Contains(entry["msg"].(string), "circuit breaker") {
		t.Errorf("log entry = %v, want a warning about catalog going from closed to open", entry)
	}
}
