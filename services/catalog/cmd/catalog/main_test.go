package main

import (
	"strings"
	"testing"

	"github.com/kelseyhightower/envconfig"
)

func loadFromEnvironment(t *testing.T) (config, error) {
	t.Helper()
	for _, variable := range []string{"CATALOG_DB_HOST", "CATALOG_DB_NAME", "CATALOG_DB_USER", "CATALOG_DB_PASSWORD"} {
		t.Setenv(variable, "x")
	}
	var settings config
	if err := envconfig.Process("catalog", &settings); err != nil {
		t.Fatalf("process: %v", err)
	}
	return settings, settings.validate()
}

func TestConfig_TheLimitOfRequestsInFlight(t *testing.T) {
	settings, err := loadFromEnvironment(t)
	if err != nil || settings.MaxInFlight != 200 {
		t.Fatalf("got (%d, %v), want 200 by default", settings.MaxInFlight, err)
	}

	t.Setenv("CATALOG_MAX_IN_FLIGHT", "7")
	if settings, err = loadFromEnvironment(t); err != nil || settings.MaxInFlight != 7 {
		t.Errorf("got (%d, %v), want 7 from the environment", settings.MaxInFlight, err)
	}

	for _, value := range []string{"0", "-1"} {
		t.Setenv("CATALOG_MAX_IN_FLIGHT", value)
		if _, err := loadFromEnvironment(t); err == nil || !strings.Contains(err.Error(), "CATALOG_MAX_IN_FLIGHT") {
			t.Errorf("%s: err = %v, want an error that names the variable", value, err)
		}
	}
}
