package config

import (
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

// setRequiredDatabaseSettings sets the USERS_* variables that have no default.
func setRequiredDatabaseSettings(t *testing.T) {
	t.Helper()
	t.Setenv("USERS_CATALOG_ADDR", "catalog:50051")
	t.Setenv("USERS_DB_HOST", "db.internal")
	t.Setenv("USERS_DB_NAME", "users")
	t.Setenv("USERS_DB_USER", "users")
	t.Setenv("USERS_DB_PASSWORD", "secret")
}

func TestLoadConfig_AppliesDefaults(t *testing.T) {
	setRequiredDatabaseSettings(t)

	got, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got.DBPort != "5432" || got.DBSSLMode != "disable" || got.GRPCAddr != ":50052" ||
		got.GRPCReflection || got.LogLevel != "info" {
		t.Errorf("config = %+v, want port 5432, sslmode disable, addr :50052, reflection off, level info", got)
	}
}

func TestLoadConfig_CatalogDefaults(t *testing.T) {
	setRequiredDatabaseSettings(t)

	got, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got.CatalogAddr != "catalog:50051" || got.CatalogTimeout != 2*time.Second || got.CatalogTLS ||
		got.CatalogBreakerMinRequests != 5 || got.CatalogBreakerFailureRatio != 0.6 ||
		got.CatalogBreakerWindow != 30*time.Second || got.CatalogBreakerOpenTimeout != 30*time.Second {
		t.Errorf("config = %+v, want timeout 2s, TLS off, breaker 5 calls / 60%% / 30s window / 30s open", got)
	}
}

func TestLoadConfig_ReadsTheCatalogSettingsFromTheEnvironment(t *testing.T) {
	setRequiredDatabaseSettings(t)
	t.Setenv("USERS_CATALOG_ADDR", "catalog.prod:443")
	t.Setenv("USERS_CATALOG_TIMEOUT", "750ms")
	t.Setenv("USERS_CATALOG_TLS", "true")
	t.Setenv("USERS_CATALOG_BREAKER_MIN_REQUESTS", "10")
	t.Setenv("USERS_CATALOG_BREAKER_FAILURE_RATIO", "0.5")
	t.Setenv("USERS_CATALOG_BREAKER_WINDOW", "1m")
	t.Setenv("USERS_CATALOG_BREAKER_OPEN_TIMEOUT", "10s")

	got, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got.CatalogAddr != "catalog.prod:443" || got.CatalogTimeout != 750*time.Millisecond || !got.CatalogTLS ||
		got.CatalogBreakerMinRequests != 10 || got.CatalogBreakerFailureRatio != 0.5 ||
		got.CatalogBreakerWindow != time.Minute || got.CatalogBreakerOpenTimeout != 10*time.Second {
		t.Errorf("config = %+v, want every catalog value from the environment", got)
	}
}

func TestLoadConfig_RejectsNonsensicalCatalogSettings(t *testing.T) {
	tests := []struct {
		variable string
		value    string
	}{
		{"USERS_CATALOG_TIMEOUT", "0s"},
		{"USERS_CATALOG_TIMEOUT", "-1s"},
		{"USERS_CATALOG_BREAKER_MIN_REQUESTS", "0"},
		{"USERS_CATALOG_BREAKER_FAILURE_RATIO", "0"},
		{"USERS_CATALOG_BREAKER_FAILURE_RATIO", "1.5"},
		{"USERS_CATALOG_BREAKER_WINDOW", "0s"},
		{"USERS_CATALOG_BREAKER_OPEN_TIMEOUT", "0s"},
	}

	for _, testCase := range tests {
		t.Run(testCase.variable+"="+testCase.value, func(t *testing.T) {
			setRequiredDatabaseSettings(t)
			t.Setenv(testCase.variable, testCase.value)

			_, err := Load()

			if err == nil || !strings.Contains(err.Error(), testCase.variable) {
				t.Errorf("err = %v, want an error that names %s", err, testCase.variable)
			}
		})
	}
}

func TestLoadConfig_ReadsEveryValueFromTheEnvironment(t *testing.T) {
	setRequiredDatabaseSettings(t)
	t.Setenv("USERS_DB_PORT", "6543")
	t.Setenv("USERS_DB_SSLMODE", "require")
	t.Setenv("USERS_GRPC_ADDR", ":9000")
	t.Setenv("USERS_GRPC_REFLECTION", "true")
	t.Setenv("USERS_LOG_LEVEL", "debug")

	got, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got.DBHost != "db.internal" || got.DBPort != "6543" || got.DBSSLMode != "require" ||
		got.GRPCAddr != ":9000" || !got.GRPCReflection || got.LogLevel != "debug" {
		t.Errorf("config = %+v, want every value from the environment", got)
	}
}

func TestLoadConfig_FailsWithoutRequiredSettings(t *testing.T) {
	for _, missing := range []string{"USERS_DB_HOST", "USERS_DB_NAME", "USERS_DB_USER", "USERS_DB_PASSWORD", "USERS_CATALOG_ADDR"} {
		t.Run(missing, func(t *testing.T) {
			setRequiredDatabaseSettings(t)
			os.Unsetenv(missing) // t.Setenv above restores the variable when the test ends

			_, err := Load()

			if err == nil || !strings.Contains(err.Error(), strings.TrimPrefix(missing, "USERS_")) {
				t.Errorf("err = %v, want an error that names the missing setting", err)
			}
		})
	}
}

func TestConfig_DatabaseURL_EscapesSpecialCharacters(t *testing.T) {
	settings := Config{
		DBHost: "db.internal", DBPort: "5432", DBName: "users", DBUser: "us er", DBPassword: "p@ss:w/rd?#", DBSSLMode: "disable",
	}

	parsed, err := url.Parse(settings.DatabaseURL())
	if err != nil {
		t.Fatalf("DatabaseURL is not a valid URL: %v", err)
	}

	password, _ := parsed.User.Password()
	if parsed.Host != "db.internal:5432" || parsed.Path != "/users" || parsed.User.Username() != "us er" ||
		password != "p@ss:w/rd?#" || parsed.Query().Get("sslmode") != "disable" {
		t.Errorf("parsed %q = host %q, path %q, user %q, password %q; want the values unchanged after parsing",
			settings.DatabaseURL(), parsed.Host, parsed.Path, parsed.User.Username(), password)
	}
}

func TestLoadConfig_TheLimitOfRequestsInFlight(t *testing.T) {
	setRequiredDatabaseSettings(t)
	got, err := Load()
	if err != nil || got.MaxInFlight != 200 {
		t.Fatalf("got (%d, %v), want 200 by default", got.MaxInFlight, err)
	}

	t.Setenv("USERS_MAX_IN_FLIGHT", "7")
	if got, err = Load(); err != nil || got.MaxInFlight != 7 {
		t.Errorf("got (%d, %v), want 7 from the environment", got.MaxInFlight, err)
	}

	for _, value := range []string{"0", "-1"} {
		t.Setenv("USERS_MAX_IN_FLIGHT", value)
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "USERS_MAX_IN_FLIGHT") {
			t.Errorf("%s: err = %v, want an error that names the variable", value, err)
		}
	}
}
