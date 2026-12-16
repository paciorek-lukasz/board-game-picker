package config

import (
	"os"
	"strings"
	"testing"
	"time"
)

// setRequiredEnvironment sets everything that has no default.
func setRequiredEnvironment(t *testing.T) {
	t.Helper()
	t.Setenv("GATEWAY_CATALOG_ADDR", "catalog:50051")
	t.Setenv("GATEWAY_RECOMMENDGAME_ADDR", "recommendgame:50053")
}

func TestLoad_UsesTheDefaultsWhenOnlyTheRequiredValuesAreSet(t *testing.T) {
	setRequiredEnvironment(t)

	settings, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	want := Config{
		HTTPAddr: ":8080", MaxInFlight: 200, LogLevel: "info",
		CatalogAddr: "catalog:50051", RecommendGameAddr: "recommendgame:50053",
		CallTimeout: 4 * time.Second, RequestTimeout: 8 * time.Second,
		BreakerMinRequests: 5, BreakerFailureRatio: 0.6, BreakerWindow: 30 * time.Second, BreakerOpenTimeout: 30 * time.Second,
	}
	if settings != want {
		t.Errorf("settings = %+v, want %+v", settings, want)
	}
}

func TestLoad_ReadsTheEnvironment(t *testing.T) {
	setRequiredEnvironment(t)
	t.Setenv("GATEWAY_HTTP_ADDR", "127.0.0.1:9000")
	t.Setenv("GATEWAY_MAX_IN_FLIGHT", "50")
	t.Setenv("GATEWAY_LOG_LEVEL", "debug")
	t.Setenv("GATEWAY_CALL_TIMEOUT", "1s")
	t.Setenv("GATEWAY_REQUEST_TIMEOUT", "3s")
	t.Setenv("GATEWAY_BREAKER_MIN_REQUESTS", "10")
	t.Setenv("GATEWAY_BREAKER_FAILURE_RATIO", "0.5")
	t.Setenv("GATEWAY_BREAKER_WINDOW", "1m")
	t.Setenv("GATEWAY_BREAKER_OPEN_TIMEOUT", "10s")

	settings, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	want := Config{
		HTTPAddr: "127.0.0.1:9000", MaxInFlight: 50, LogLevel: "debug",
		CatalogAddr: "catalog:50051", RecommendGameAddr: "recommendgame:50053",
		CallTimeout: time.Second, RequestTimeout: 3 * time.Second,
		BreakerMinRequests: 10, BreakerFailureRatio: 0.5, BreakerWindow: time.Minute, BreakerOpenTimeout: 10 * time.Second,
	}
	if settings != want {
		t.Errorf("settings = %+v, want %+v", settings, want)
	}
}

func TestLoad_RejectsAMissingServiceAddress(t *testing.T) {
	for _, variable := range []string{"GATEWAY_CATALOG_ADDR", "GATEWAY_RECOMMENDGAME_ADDR"} {
		t.Run(variable, func(t *testing.T) {
			setRequiredEnvironment(t)
			t.Setenv(variable, "") // makes the test restore the variable afterwards
			if err := os.Unsetenv(variable); err != nil {
				t.Fatal(err)
			}

			_, err := Load()

			// the library names the key without the prefix
			if keyName := strings.TrimPrefix(variable, "GATEWAY_"); err == nil || !strings.Contains(err.Error(), keyName) {
				t.Errorf("error = %v, want one that mentions %s", err, keyName)
			}
		})
	}
}

func TestLoad_RejectsAnInvalidValueAndNamesTheVariable(t *testing.T) {
	testCases := []struct {
		name     string
		variable string
		value    string
	}{
		{"zero requests in flight", "GATEWAY_MAX_IN_FLIGHT", "0"},
		{"negative requests in flight", "GATEWAY_MAX_IN_FLIGHT", "-5"},
		{"requests in flight that are not a number", "GATEWAY_MAX_IN_FLIGHT", "many"},
		{"zero call timeout", "GATEWAY_CALL_TIMEOUT", "0s"},
		{"negative request timeout", "GATEWAY_REQUEST_TIMEOUT", "-1s"},
		{"timeout without a unit", "GATEWAY_CALL_TIMEOUT", "4"},
		{"zero breaker minimum of requests", "GATEWAY_BREAKER_MIN_REQUESTS", "0"},
		{"breaker failure ratio of zero", "GATEWAY_BREAKER_FAILURE_RATIO", "0"},
		{"breaker failure ratio above one", "GATEWAY_BREAKER_FAILURE_RATIO", "1.5"},
		{"zero breaker window", "GATEWAY_BREAKER_WINDOW", "0s"},
		{"zero breaker open timeout", "GATEWAY_BREAKER_OPEN_TIMEOUT", "0s"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			setRequiredEnvironment(t)
			t.Setenv(testCase.variable, testCase.value)

			_, err := Load()

			if err == nil {
				t.Fatal("want an error, got none")
			}
			if !strings.Contains(err.Error(), testCase.variable) {
				t.Errorf("error %q does not mention %s", err, testCase.variable)
			}
		})
	}
}

func TestLoad_RejectsACallTimeoutLongerThanTheRequestTimeout(t *testing.T) {
	setRequiredEnvironment(t)
	t.Setenv("GATEWAY_CALL_TIMEOUT", "10s")
	t.Setenv("GATEWAY_REQUEST_TIMEOUT", "8s")

	_, err := Load()

	if err == nil || !strings.Contains(err.Error(), "GATEWAY_CALL_TIMEOUT") {
		t.Errorf("error = %v, want one that mentions GATEWAY_CALL_TIMEOUT", err)
	}
}
