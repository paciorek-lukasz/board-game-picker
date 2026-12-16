// Package config reads the settings of the gateway from GATEWAY_* environment variables.
package config

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"time"

	"github.com/kelseyhightower/envconfig"
)

// Config is what the gateway reads from GATEWAY_* environment variables.
type Config struct {
	HTTPAddr string `envconfig:"HTTP_ADDR" default:":8080"`

	// MaxInFlight is how many requests are served at the same time; further ones are rejected
	// at once (ADR 0004). Health checks are not counted.
	MaxInFlight int `envconfig:"MAX_IN_FLIGHT" default:"200"`

	LogLevel string `envconfig:"LOG_LEVEL" default:"info"` // debug, info, warn or error

	// The services behind the gateway (host:port of their gRPC servers), plaintext inside the cluster.
	CatalogAddr       string `envconfig:"CATALOG_ADDR" required:"true"`
	RecommendGameAddr string `envconfig:"RECOMMENDGAME_ADDR" required:"true"`
	AuthAddr          string `envconfig:"AUTH_ADDR" required:"true"`
	UsersAddr         string `envconfig:"USERS_ADDR" required:"true"`

	// JWTPublicKey is the Ed25519 public key (PEM, PKIX) that checks the signature of access tokens;
	// the private half is a secret of auth. It is no secret, so it may be in a ConfigMap.
	JWTPublicKey string `envconfig:"JWT_PUBLIC_KEY" required:"true"`

	// CookieSecure marks the cookie of the refresh token Secure, so that a browser sends it only
	// over HTTPS. Turn it off only for local work over plain HTTP.
	CookieSecure bool `envconfig:"COOKIE_SECURE" default:"true"`

	// CallTimeout limits one call of a service, retries included. RequestTimeout limits a whole
	// request, so it covers several calls one after another.
	CallTimeout    time.Duration `envconfig:"CALL_TIMEOUT" default:"4s"`
	RequestTimeout time.Duration `envconfig:"REQUEST_TIMEOUT" default:"8s"`

	// Circuit breaker, one for each service: it opens when at least MIN_REQUESTS calls in the
	// WINDOW were made and FAILURE_RATIO of them failed, and stays open for OPEN_TIMEOUT.
	BreakerMinRequests  uint32        `envconfig:"BREAKER_MIN_REQUESTS" default:"5"`
	BreakerFailureRatio float64       `envconfig:"BREAKER_FAILURE_RATIO" default:"0.6"`
	BreakerWindow       time.Duration `envconfig:"BREAKER_WINDOW" default:"30s"`
	BreakerOpenTimeout  time.Duration `envconfig:"BREAKER_OPEN_TIMEOUT" default:"30s"`
}

// Load reads the configuration from the environment.
func Load() (Config, error) {
	var settings Config
	if err := envconfig.Process("gateway", &settings); err != nil {
		return Config{}, fmt.Errorf("load config: %w", err)
	}
	if err := settings.validate(); err != nil {
		return Config{}, err
	}
	return settings, nil
}

func (settings Config) validate() error {
	if _, err := settings.PublicKey(); err != nil {
		return err
	}
	switch {
	case settings.MaxInFlight < 1:
		return fmt.Errorf("invalid GATEWAY_MAX_IN_FLIGHT %d: must be at least 1", settings.MaxInFlight)
	case settings.CallTimeout <= 0:
		return fmt.Errorf("invalid GATEWAY_CALL_TIMEOUT %s: must be positive", settings.CallTimeout)
	case settings.RequestTimeout <= 0:
		return fmt.Errorf("invalid GATEWAY_REQUEST_TIMEOUT %s: must be positive", settings.RequestTimeout)
	case settings.CallTimeout > settings.RequestTimeout:
		return fmt.Errorf("invalid GATEWAY_CALL_TIMEOUT %s: must not be longer than GATEWAY_REQUEST_TIMEOUT %s",
			settings.CallTimeout, settings.RequestTimeout)
	case settings.BreakerMinRequests == 0:
		return fmt.Errorf("invalid GATEWAY_BREAKER_MIN_REQUESTS 0: must be at least 1")
	case settings.BreakerFailureRatio <= 0 || settings.BreakerFailureRatio > 1:
		return fmt.Errorf("invalid GATEWAY_BREAKER_FAILURE_RATIO %v: must be above 0 and at most 1", settings.BreakerFailureRatio)
	case settings.BreakerWindow <= 0:
		return fmt.Errorf("invalid GATEWAY_BREAKER_WINDOW %s: must be positive", settings.BreakerWindow)
	case settings.BreakerOpenTimeout <= 0:
		return fmt.Errorf("invalid GATEWAY_BREAKER_OPEN_TIMEOUT %s: must be positive", settings.BreakerOpenTimeout)
	}
	return nil
}

// PublicKey parses JWTPublicKey. The error never repeats the value.
func (settings Config) PublicKey() (ed25519.PublicKey, error) {
	block, _ := pem.Decode([]byte(settings.JWTPublicKey))
	if block == nil {
		return nil, fmt.Errorf("invalid GATEWAY_JWT_PUBLIC_KEY: not a PEM block")
	}
	parsedKey, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("invalid GATEWAY_JWT_PUBLIC_KEY: not a PKIX public key: %w", err)
	}
	publicKey, ok := parsedKey.(ed25519.PublicKey)
	if !ok {
		return nil, fmt.Errorf("invalid GATEWAY_JWT_PUBLIC_KEY: an Ed25519 key is required, got %T", parsedKey)
	}
	return publicKey, nil
}
