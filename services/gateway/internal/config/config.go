// Package config reads the settings of the gateway from GATEWAY_* environment variables.
package config

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/kelseyhightower/envconfig"
)

// Config is what the gateway reads from GATEWAY_* environment variables.
type Config struct {
	HTTPAddr string `envconfig:"HTTP_ADDR" default:":8080"`

	// MaxInFlight is how many requests are served at the same time; further ones are rejected
	// at once (ADR 0004). Health checks are not counted. Every request in flight holds its answer in
	// memory (a shelf of 20 games is tens of KB), so this bounds the memory of the container: measured
	// under a flood of 400 connections, 200 took the gateway to 56-60 of 64 MiB, 100 to 47 MiB.
	MaxInFlight int `envconfig:"MAX_IN_FLIGHT" default:"100"`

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

	// Rate limits per minute (ADR 0004): sign-ins and registrations per address, all other
	// requests per address, and requests per signed-in account. A limit is a bucket of that many
	// tokens, so a new client may send the whole limit at once. RATE_LIMIT_MAX_KEYS bounds how
	// many addresses (and accounts) are remembered.
	LoginRatePerMinute   int `envconfig:"LOGIN_RATE_PER_MINUTE" default:"10"`
	RequestRatePerMinute int `envconfig:"REQUEST_RATE_PER_MINUTE" default:"120"`
	AccountRatePerMinute int `envconfig:"ACCOUNT_RATE_PER_MINUTE" default:"600"`
	RateLimitMaxKeys     int `envconfig:"RATE_LIMIT_MAX_KEYS" default:"10000"`

	// TrustedProxies are the networks (CIDR) of the proxies in front of the gateway. Only a
	// connection from one of them may tell, in X-Forwarded-For, which address a client has. Empty
	// means nobody is believed, which is right for local work without a proxy.
	TrustedProxies []string `envconfig:"TRUSTED_PROXIES"`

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
	settings.TrustedProxies = withoutSpaces(settings.TrustedProxies)
	if err := settings.validate(); err != nil {
		return Config{}, err
	}
	return settings, nil
}

// withoutSpaces trims the entries of a list written as "a, b" and drops the empty ones.
func withoutSpaces(entries []string) []string {
	var trimmed []string
	for _, entry := range entries {
		if entry = strings.TrimSpace(entry); entry != "" {
			trimmed = append(trimmed, entry)
		}
	}
	return trimmed
}

func (settings Config) validate() error {
	if _, err := settings.PublicKey(); err != nil {
		return err
	}
	if err := settings.checkTrustedProxies(); err != nil {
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
	case settings.LoginRatePerMinute < 1:
		return fmt.Errorf("invalid GATEWAY_LOGIN_RATE_PER_MINUTE %d: must be at least 1", settings.LoginRatePerMinute)
	case settings.RequestRatePerMinute < 1:
		return fmt.Errorf("invalid GATEWAY_REQUEST_RATE_PER_MINUTE %d: must be at least 1", settings.RequestRatePerMinute)
	case settings.AccountRatePerMinute < 1:
		return fmt.Errorf("invalid GATEWAY_ACCOUNT_RATE_PER_MINUTE %d: must be at least 1", settings.AccountRatePerMinute)
	case settings.RateLimitMaxKeys < 1:
		return fmt.Errorf("invalid GATEWAY_RATE_LIMIT_MAX_KEYS %d: must be at least 1", settings.RateLimitMaxKeys)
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

func (settings Config) checkTrustedProxies() error {
	for _, network := range settings.TrustedProxies {
		if _, err := netip.ParsePrefix(network); err != nil {
			return fmt.Errorf("invalid GATEWAY_TRUSTED_PROXIES entry %q: want a network such as 10.42.0.0/16: %w", network, err)
		}
	}
	return nil
}

// TrustedProxyNetworks parses TrustedProxies, which Load has checked.
func (settings Config) TrustedProxyNetworks() []netip.Prefix {
	var networks []netip.Prefix
	for _, network := range settings.TrustedProxies {
		networks = append(networks, netip.MustParsePrefix(network))
	}
	return networks
}
