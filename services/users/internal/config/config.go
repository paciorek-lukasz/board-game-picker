// Package config reads the settings of the users service from USERS_* environment variables.
package config

import (
	"fmt"
	"net"
	"net/url"
	"time"

	"github.com/kelseyhightower/envconfig"
)

// Config is read from USERS_* environment variables.
type Config struct {
	// Database: host, port, name and sslmode are plain settings (ConfigMap),
	// user and password are secrets (Kubernetes Secret).
	DBHost     string `envconfig:"DB_HOST" required:"true"`
	DBPort     string `envconfig:"DB_PORT" default:"5432"`
	DBName     string `envconfig:"DB_NAME" required:"true"`
	DBUser     string `envconfig:"DB_USER" required:"true"`
	DBPassword string `envconfig:"DB_PASSWORD" required:"true"`
	DBSSLMode  string `envconfig:"DB_SSLMODE" default:"disable"`

	// The catalog service, asked whether a game exists before it goes on a shelf.
	CatalogAddr    string        `envconfig:"CATALOG_ADDR" required:"true"`
	CatalogTimeout time.Duration `envconfig:"CATALOG_TIMEOUT" default:"2s"` // one call, retries included
	CatalogTLS     bool          `envconfig:"CATALOG_TLS" default:"false"`  // plaintext unless set

	// Circuit breaker of the catalog client: it opens when at least MIN_REQUESTS calls in the
	// WINDOW were made and FAILURE_RATIO of them failed, and stays open for OPEN_TIMEOUT.
	CatalogBreakerMinRequests  uint32        `envconfig:"CATALOG_BREAKER_MIN_REQUESTS" default:"5"`
	CatalogBreakerFailureRatio float64       `envconfig:"CATALOG_BREAKER_FAILURE_RATIO" default:"0.6"`
	CatalogBreakerWindow       time.Duration `envconfig:"CATALOG_BREAKER_WINDOW" default:"30s"`
	CatalogBreakerOpenTimeout  time.Duration `envconfig:"CATALOG_BREAKER_OPEN_TIMEOUT" default:"30s"`

	// MaxInFlight is how many requests are served at the same time; further ones are rejected
	// at once. It bounds the memory the service needs under load.
	MaxInFlight int `envconfig:"MAX_IN_FLIGHT" default:"200"`

	GRPCAddr string `envconfig:"GRPC_ADDR" default:":50052"`
	// GRPCReflection exposes the full API description to anyone who can reach the
	// port (handy for grpcurl in development), so it is off unless asked for.
	GRPCReflection bool   `envconfig:"GRPC_REFLECTION" default:"false"`
	LogLevel       string `envconfig:"LOG_LEVEL" default:"info"` // debug, info, warn or error
}

// Load reads the configuration from the environment.
func Load() (Config, error) {
	var settings Config
	if err := envconfig.Process("users", &settings); err != nil {
		return Config{}, fmt.Errorf("load config: %w", err)
	}
	if err := settings.validate(); err != nil {
		return Config{}, err
	}
	return settings, nil
}

// validate rejects values that would make the catalog client misbehave silently (a zero
// timeout, a breaker that trips on nothing or never closes).
func (settings Config) validate() error {
	switch {
	case settings.MaxInFlight < 1:
		return fmt.Errorf("invalid USERS_MAX_IN_FLIGHT %d: must be at least 1", settings.MaxInFlight)
	case settings.CatalogTimeout <= 0:
		return fmt.Errorf("invalid USERS_CATALOG_TIMEOUT %s: must be positive", settings.CatalogTimeout)
	case settings.CatalogBreakerMinRequests == 0:
		return fmt.Errorf("invalid USERS_CATALOG_BREAKER_MIN_REQUESTS 0: must be at least 1")
	case settings.CatalogBreakerFailureRatio <= 0 || settings.CatalogBreakerFailureRatio > 1:
		return fmt.Errorf("invalid USERS_CATALOG_BREAKER_FAILURE_RATIO %v: must be above 0 and at most 1", settings.CatalogBreakerFailureRatio)
	case settings.CatalogBreakerWindow <= 0:
		return fmt.Errorf("invalid USERS_CATALOG_BREAKER_WINDOW %s: must be positive", settings.CatalogBreakerWindow)
	case settings.CatalogBreakerOpenTimeout <= 0:
		return fmt.Errorf("invalid USERS_CATALOG_BREAKER_OPEN_TIMEOUT %s: must be positive", settings.CatalogBreakerOpenTimeout)
	}
	return nil
}

// DatabaseURL builds the PostgreSQL connection URL. url.UserPassword takes
// care of escaping special characters in the user name and password.
func (settings Config) DatabaseURL() string {
	databaseURL := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(settings.DBUser, settings.DBPassword),
		Host:     net.JoinHostPort(settings.DBHost, settings.DBPort),
		Path:     "/" + settings.DBName,
		RawQuery: url.Values{"sslmode": {settings.DBSSLMode}}.Encode(),
	}

	return databaseURL.String()
}
