// Package config reads the settings of the users service from USERS_* environment variables.
package config

import (
	"fmt"
	"net"
	"net/url"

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
	return settings, nil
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
