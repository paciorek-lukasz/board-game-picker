// Package config reads the settings of the gateway from GATEWAY_* environment variables.
package config

import (
	"fmt"

	"github.com/kelseyhightower/envconfig"
)

// Config is what the gateway reads from GATEWAY_* environment variables.
type Config struct {
	HTTPAddr string `envconfig:"HTTP_ADDR" default:":8080"`

	// MaxInFlight is how many requests are served at the same time; further ones are rejected
	// at once (ADR 0004). Health checks are not counted.
	MaxInFlight int `envconfig:"MAX_IN_FLIGHT" default:"200"`

	LogLevel string `envconfig:"LOG_LEVEL" default:"info"` // debug, info, warn or error
}

// Load reads the configuration from the environment.
func Load() (Config, error) {
	var settings Config
	if err := envconfig.Process("gateway", &settings); err != nil {
		return Config{}, fmt.Errorf("load config: %w", err)
	}
	if settings.MaxInFlight < 1 {
		return Config{}, fmt.Errorf("invalid GATEWAY_MAX_IN_FLIGHT %d: must be at least 1", settings.MaxInFlight)
	}
	return settings, nil
}
