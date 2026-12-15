package config

import (
	"strings"
	"testing"
)

func TestLoad_UsesTheDefaultsWhenNothingIsSet(t *testing.T) {
	settings, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	want := Config{HTTPAddr: ":8080", MaxInFlight: 200, LogLevel: "info"}
	if settings != want {
		t.Errorf("settings = %+v, want %+v", settings, want)
	}
}

func TestLoad_ReadsTheEnvironment(t *testing.T) {
	t.Setenv("GATEWAY_HTTP_ADDR", "127.0.0.1:9000")
	t.Setenv("GATEWAY_MAX_IN_FLIGHT", "50")
	t.Setenv("GATEWAY_LOG_LEVEL", "debug")

	settings, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	want := Config{HTTPAddr: "127.0.0.1:9000", MaxInFlight: 50, LogLevel: "debug"}
	if settings != want {
		t.Errorf("settings = %+v, want %+v", settings, want)
	}
}

func TestLoad_RejectsAnInvalidValueAndNamesTheVariable(t *testing.T) {
	testCases := []struct {
		name          string
		variable      string
		value         string
		wantInMessage string
	}{
		{"zero requests in flight", "GATEWAY_MAX_IN_FLIGHT", "0", "GATEWAY_MAX_IN_FLIGHT"},
		{"negative requests in flight", "GATEWAY_MAX_IN_FLIGHT", "-5", "GATEWAY_MAX_IN_FLIGHT"},
		{"requests in flight that are not a number", "GATEWAY_MAX_IN_FLIGHT", "many", "GATEWAY_MAX_IN_FLIGHT"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Setenv(testCase.variable, testCase.value)

			_, err := Load()

			if err == nil {
				t.Fatal("want an error, got none")
			}
			if !strings.Contains(err.Error(), testCase.wantInMessage) {
				t.Errorf("error %q does not mention %s", err, testCase.wantInMessage)
			}
		})
	}
}
