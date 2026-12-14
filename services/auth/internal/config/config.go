// Package config reads the settings of the auth service from AUTH_* environment variables.
package config

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net"
	"net/url"
	"time"

	"github.com/kelseyhightower/envconfig"
)

// Database is where the data of the service is.
type Database struct {
	// Database: host, port, name and sslmode are plain settings (ConfigMap),
	// user and password are secrets (Kubernetes Secret).
	DBHost     string `envconfig:"DB_HOST" required:"true"`
	DBPort     string `envconfig:"DB_PORT" default:"5432"`
	DBName     string `envconfig:"DB_NAME" required:"true"`
	DBUser     string `envconfig:"DB_USER" required:"true"`
	DBPassword string `envconfig:"DB_PASSWORD" required:"true"`
	DBSSLMode  string `envconfig:"DB_SSLMODE" default:"disable"`
}

// UsersConnection is how to reach the users service.
type UsersConnection struct {
	// The users service, where the profiles live.
	UsersAddr    string        `envconfig:"USERS_ADDR" required:"true"`
	UsersTimeout time.Duration `envconfig:"USERS_TIMEOUT" default:"2s"` // one call, retries included
	UsersTLS     bool          `envconfig:"USERS_TLS" default:"false"`  // plaintext unless set

	// Circuit breaker of the users client: it opens when at least MIN_REQUESTS calls in the
	// WINDOW were made and FAILURE_RATIO of them failed, and stays open for OPEN_TIMEOUT.
	UsersBreakerMinRequests  uint32        `envconfig:"USERS_BREAKER_MIN_REQUESTS" default:"5"`
	UsersBreakerFailureRatio float64       `envconfig:"USERS_BREAKER_FAILURE_RATIO" default:"0.6"`
	UsersBreakerWindow       time.Duration `envconfig:"USERS_BREAKER_WINDOW" default:"30s"`
	UsersBreakerOpenTimeout  time.Duration `envconfig:"USERS_BREAKER_OPEN_TIMEOUT" default:"30s"`
}

// Config is what the server reads from AUTH_* environment variables.
type Config struct {
	Database
	UsersConnection

	// The Ed25519 private key that signs access tokens, PEM (PKCS #8), a secret. Generate with
	// `openssl genpkey -algorithm ed25519`.
	JWTPrivateKey string `envconfig:"JWT_PRIVATE_KEY" required:"true"`

	// MaxConcurrentHashing is how many passwords are hashed at once; further ones wait. Every
	// hash takes 12 MiB, so this bounds the memory of the service (ADR 0003).
	MaxConcurrentHashing int `envconfig:"MAX_CONCURRENT_HASHING" default:"1"`

	// MaxInFlight is how many requests are served at the same time; further ones are rejected
	// at once. 100 requests waiting to hash fit in the timeout of a call (ADR 0003).
	MaxInFlight int `envconfig:"MAX_IN_FLIGHT" default:"100"`

	GRPCAddr string `envconfig:"GRPC_ADDR" default:":50054"`
	// GRPCReflection exposes the full API description to anyone who can reach the
	// port (handy for grpcurl in development), so it is off unless asked for.
	GRPCReflection bool   `envconfig:"GRPC_REFLECTION" default:"false"`
	LogLevel       string `envconfig:"LOG_LEVEL" default:"info"` // debug, info, warn or error
}

// Load reads the configuration from the environment.
func Load() (Config, error) {
	var settings Config
	if err := envconfig.Process("auth", &settings); err != nil {
		return Config{}, fmt.Errorf("load config: %w", err)
	}
	if err := settings.validate(); err != nil {
		return Config{}, err
	}
	return settings, nil
}

func (settings Config) validate() error {
	if _, err := settings.PrivateKey(); err != nil {
		return err
	}
	switch {
	case settings.MaxInFlight < 1:
		return fmt.Errorf("invalid AUTH_MAX_IN_FLIGHT %d: must be at least 1", settings.MaxInFlight)
	case settings.MaxConcurrentHashing < 1:
		return fmt.Errorf("invalid AUTH_MAX_CONCURRENT_HASHING %d: must be at least 1", settings.MaxConcurrentHashing)
	}
	return settings.UsersConnection.validate()
}

func (settings UsersConnection) validate() error {
	switch {
	case settings.UsersTimeout <= 0:
		return fmt.Errorf("invalid AUTH_USERS_TIMEOUT %s: must be positive", settings.UsersTimeout)
	case settings.UsersBreakerMinRequests == 0:
		return fmt.Errorf("invalid AUTH_USERS_BREAKER_MIN_REQUESTS 0: must be at least 1")
	case settings.UsersBreakerFailureRatio <= 0 || settings.UsersBreakerFailureRatio > 1:
		return fmt.Errorf("invalid AUTH_USERS_BREAKER_FAILURE_RATIO %v: must be above 0 and at most 1", settings.UsersBreakerFailureRatio)
	case settings.UsersBreakerWindow <= 0:
		return fmt.Errorf("invalid AUTH_USERS_BREAKER_WINDOW %s: must be positive", settings.UsersBreakerWindow)
	case settings.UsersBreakerOpenTimeout <= 0:
		return fmt.Errorf("invalid AUTH_USERS_BREAKER_OPEN_TIMEOUT %s: must be positive", settings.UsersBreakerOpenTimeout)
	}
	return nil
}

// Seed is what `auth seed` reads. It signs no tokens, so it needs no key.
type Seed struct {
	Database
	UsersConnection

	// DemoPassword is shared by the demo accounts and public by design; AdminPassword is a secret.
	DemoPassword  string `envconfig:"SEED_DEMO_PASSWORD" required:"true"`
	AdminPassword string `envconfig:"SEED_ADMIN_PASSWORD" required:"true"`
}

// LoadSeed reads the settings of `auth seed`.
func LoadSeed() (Seed, error) {
	var settings Seed
	if err := envconfig.Process("auth", &settings); err != nil {
		return Seed{}, fmt.Errorf("load seed config: %w", err)
	}
	if settings.DemoPassword == "" {
		return Seed{}, fmt.Errorf("AUTH_SEED_DEMO_PASSWORD is empty")
	}
	if settings.AdminPassword == "" {
		return Seed{}, fmt.Errorf("AUTH_SEED_ADMIN_PASSWORD is empty")
	}
	if err := settings.UsersConnection.validate(); err != nil {
		return Seed{}, err
	}
	return settings, nil
}

// PrivateKey parses JWTPrivateKey. The error never repeats the value.
func (settings Config) PrivateKey() (ed25519.PrivateKey, error) {
	block, _ := pem.Decode([]byte(settings.JWTPrivateKey))
	if block == nil {
		return nil, fmt.Errorf("invalid AUTH_JWT_PRIVATE_KEY: not a PEM block")
	}
	parsedKey, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("invalid AUTH_JWT_PRIVATE_KEY: not a PKCS #8 private key: %w", err)
	}
	privateKey, ok := parsedKey.(ed25519.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("invalid AUTH_JWT_PRIVATE_KEY: an Ed25519 key is required, got %T", parsedKey)
	}
	return privateKey, nil
}

// DatabaseURL builds the PostgreSQL connection URL. url.UserPassword takes
// care of escaping special characters in the user name and password.
func (settings Database) DatabaseURL() string {
	databaseURL := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(settings.DBUser, settings.DBPassword),
		Host:     net.JoinHostPort(settings.DBHost, settings.DBPort),
		Path:     "/" + settings.DBName,
		RawQuery: url.Values{"sslmode": {settings.DBSSLMode}}.Encode(),
	}
	return databaseURL.String()
}
