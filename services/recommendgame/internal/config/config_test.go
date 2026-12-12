package config

import (
	"os"
	"strings"
	"testing"
	"time"
)

// setRequiredSettings sets the RECOMMEND_* variables that have no default.
func setRequiredSettings(t *testing.T) {
	t.Helper()
	t.Setenv("RECOMMEND_CATALOG_ADDR", "catalog:50051")
	t.Setenv("RECOMMEND_USERS_ADDR", "users:50052")
}

func TestLoadConfig_AppliesDefaults(t *testing.T) {
	setRequiredSettings(t)

	got, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got.GRPCAddr != ":50053" || got.GRPCReflection || got.LogLevel != "info" || got.RequestTimeout != 3*time.Second {
		t.Errorf("config = %+v, want addr :50053, reflection off, level info, request timeout 3s", got)
	}
	if got.IndexTTL != 5*time.Minute || got.MaxConcurrentRanking != 8 || got.MaxInFlight != 100 {
		t.Errorf("config = %+v, want index TTL 5m, 8 rankings at once and 100 requests in flight", got)
	}
}

func TestLoadConfig_DependencyDefaults(t *testing.T) {
	setRequiredSettings(t)

	got, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	for name, dependency := range map[string]Dependency{"catalog": got.Catalog, "users": got.Users} {
		if dependency.Timeout != 2*time.Second || dependency.TLS ||
			dependency.BreakerMinRequests != 5 || dependency.BreakerFailureRatio != 0.6 ||
			dependency.BreakerWindow != 30*time.Second || dependency.BreakerOpenTimeout != 30*time.Second {
			t.Errorf("%s = %+v, want timeout 2s, TLS off, breaker 5 calls / 60%% / 30s window / 30s open", name, dependency)
		}
	}
	if got.Catalog.Addr != "catalog:50051" || got.Users.Addr != "users:50052" {
		t.Errorf("addresses = %q and %q, want the ones from the environment", got.Catalog.Addr, got.Users.Addr)
	}
}

func TestLoadConfig_ReadsEveryDependencySettingFromTheEnvironment(t *testing.T) {
	for _, prefix := range []string{"CATALOG", "USERS"} {
		t.Run(prefix, func(t *testing.T) {
			setRequiredSettings(t)
			t.Setenv("RECOMMEND_"+prefix+"_ADDR", "dependency.prod:443")
			t.Setenv("RECOMMEND_"+prefix+"_TIMEOUT", "750ms")
			t.Setenv("RECOMMEND_"+prefix+"_TLS", "true")
			t.Setenv("RECOMMEND_"+prefix+"_BREAKER_MIN_REQUESTS", "10")
			t.Setenv("RECOMMEND_"+prefix+"_BREAKER_FAILURE_RATIO", "0.5")
			t.Setenv("RECOMMEND_"+prefix+"_BREAKER_WINDOW", "1m")
			t.Setenv("RECOMMEND_"+prefix+"_BREAKER_OPEN_TIMEOUT", "10s")

			got, err := Load()
			if err != nil {
				t.Fatalf("Load: %v", err)
			}

			dependency, other := got.Catalog, got.Users
			if prefix == "USERS" {
				dependency, other = got.Users, got.Catalog
			}

			if dependency.Addr != "dependency.prod:443" || dependency.Timeout != 750*time.Millisecond || !dependency.TLS ||
				dependency.BreakerMinRequests != 10 || dependency.BreakerFailureRatio != 0.5 ||
				dependency.BreakerWindow != time.Minute || dependency.BreakerOpenTimeout != 10*time.Second {
				t.Errorf("%s = %+v, want every value from the environment", prefix, dependency)
			}
			if other.Timeout != 2*time.Second || other.TLS {
				t.Errorf("the other dependency = %+v, want it untouched by %s settings", other, prefix)
			}
		})
	}
}

func TestLoadConfig_ReadsEveryValueFromTheEnvironment(t *testing.T) {
	setRequiredSettings(t)
	t.Setenv("RECOMMEND_GRPC_ADDR", ":9000")
	t.Setenv("RECOMMEND_GRPC_REFLECTION", "true")
	t.Setenv("RECOMMEND_LOG_LEVEL", "debug")
	t.Setenv("RECOMMEND_REQUEST_TIMEOUT", "5s")
	t.Setenv("RECOMMEND_INDEX_TTL", "30s")
	t.Setenv("RECOMMEND_MAX_CONCURRENT_RANKING", "3")
	t.Setenv("RECOMMEND_MAX_IN_FLIGHT", "7")

	got, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got.GRPCAddr != ":9000" || !got.GRPCReflection || got.LogLevel != "debug" || got.RequestTimeout != 5*time.Second ||
		got.IndexTTL != 30*time.Second || got.MaxConcurrentRanking != 3 || got.MaxInFlight != 7 {
		t.Errorf("config = %+v, want every value from the environment", got)
	}
}

func TestLoadConfig_RejectsNonsensicalSettings(t *testing.T) {
	tests := []struct {
		variable string
		value    string
	}{
		{"RECOMMEND_REQUEST_TIMEOUT", "0s"},
		{"RECOMMEND_REQUEST_TIMEOUT", "-1s"},
		{"RECOMMEND_INDEX_TTL", "0s"},
		{"RECOMMEND_INDEX_TTL", "-1m"},
		{"RECOMMEND_MAX_CONCURRENT_RANKING", "0"},
		{"RECOMMEND_MAX_CONCURRENT_RANKING", "-2"},
		{"RECOMMEND_MAX_IN_FLIGHT", "0"},
		{"RECOMMEND_MAX_IN_FLIGHT", "-1"},
		{"RECOMMEND_CATALOG_TIMEOUT", "0s"},
		{"RECOMMEND_CATALOG_TIMEOUT", "-1s"},
		{"RECOMMEND_CATALOG_BREAKER_MIN_REQUESTS", "0"},
		{"RECOMMEND_CATALOG_BREAKER_FAILURE_RATIO", "0"},
		{"RECOMMEND_CATALOG_BREAKER_FAILURE_RATIO", "1.5"},
		{"RECOMMEND_CATALOG_BREAKER_WINDOW", "0s"},
		{"RECOMMEND_CATALOG_BREAKER_OPEN_TIMEOUT", "0s"},
		{"RECOMMEND_USERS_TIMEOUT", "0s"},
		{"RECOMMEND_USERS_BREAKER_MIN_REQUESTS", "0"},
		{"RECOMMEND_USERS_BREAKER_FAILURE_RATIO", "0"},
		{"RECOMMEND_USERS_BREAKER_FAILURE_RATIO", "1.5"},
		{"RECOMMEND_USERS_BREAKER_WINDOW", "0s"},
		{"RECOMMEND_USERS_BREAKER_OPEN_TIMEOUT", "0s"},
	}

	for _, testCase := range tests {
		t.Run(testCase.variable+"="+testCase.value, func(t *testing.T) {
			setRequiredSettings(t)
			t.Setenv(testCase.variable, testCase.value)

			_, err := Load()

			if err == nil || !strings.Contains(err.Error(), testCase.variable) {
				t.Errorf("err = %v, want an error that names %s", err, testCase.variable)
			}
		})
	}
}

func TestLoadConfig_FailsWithoutRequiredSettings(t *testing.T) {
	for _, missing := range []string{"RECOMMEND_CATALOG_ADDR", "RECOMMEND_USERS_ADDR"} {
		t.Run(missing, func(t *testing.T) {
			setRequiredSettings(t)
			os.Unsetenv(missing) // t.Setenv above restores the variable when the test ends

			_, err := Load()

			if err == nil || !strings.Contains(err.Error(), strings.TrimPrefix(missing, "RECOMMEND_")) {
				t.Errorf("err = %v, want an error that names the missing setting", err)
			}
		})
	}
}
