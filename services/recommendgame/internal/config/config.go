// Package config reads the settings of the recommendgame service from RECOMMEND_* environment
// variables.
package config

import (
	"fmt"
	"time"

	"github.com/kelseyhightower/envconfig"
)

// Dependency describes how to reach one service that recommendgame calls. The fields are read
// from RECOMMEND_<NAME>_* variables, for example RECOMMEND_CATALOG_ADDR.
type Dependency struct {
	Addr    string        `envconfig:"ADDR"`                 // required; checked in validate, so that the error names the full variable
	Timeout time.Duration `envconfig:"TIMEOUT" default:"2s"` // one call, retries included
	TLS     bool          `envconfig:"TLS" default:"false"`  // plaintext unless set

	// Circuit breaker: it opens when at least BREAKER_MIN_REQUESTS calls in the BREAKER_WINDOW
	// were made and BREAKER_FAILURE_RATIO of them failed, and stays open for BREAKER_OPEN_TIMEOUT.
	BreakerMinRequests  uint32        `envconfig:"BREAKER_MIN_REQUESTS" default:"5"`
	BreakerFailureRatio float64       `envconfig:"BREAKER_FAILURE_RATIO" default:"0.6"`
	BreakerWindow       time.Duration `envconfig:"BREAKER_WINDOW" default:"30s"`
	BreakerOpenTimeout  time.Duration `envconfig:"BREAKER_OPEN_TIMEOUT" default:"30s"`
}

// Config is read from RECOMMEND_* environment variables.
type Config struct {
	Catalog Dependency `envconfig:"CATALOG"`
	Users   Dependency `envconfig:"USERS"`

	// RequestTimeout is the budget of one whole RPC: the calls to the catalog and users
	// services and the scoring have to fit in it.
	RequestTimeout time.Duration `envconfig:"REQUEST_TIMEOUT" default:"3s"`

	// IndexTTL is how long the copy of the catalog that games are compared on is used before
	// it is read again. A change in the catalog shows in the answers after at most this time.
	IndexTTL time.Duration `envconfig:"INDEX_TTL" default:"5m"`
	// MaxConcurrentRanking is how many requests compare games at the same time; the others
	// wait for their turn. It bounds the CPU and the memory the comparing takes.
	MaxConcurrentRanking int `envconfig:"MAX_CONCURRENT_RANKING" default:"8"`

	// MaxInFlight is how many requests are served at the same time; further ones are rejected
	// at once. It bounds the memory the service needs under load.
	MaxInFlight int `envconfig:"MAX_IN_FLIGHT" default:"100"`

	GRPCAddr string `envconfig:"GRPC_ADDR" default:":50053"`
	// GRPCReflection exposes the full API description to anyone who can reach the
	// port (handy for grpcurl in development), so it is off unless asked for.
	GRPCReflection bool   `envconfig:"GRPC_REFLECTION" default:"false"`
	LogLevel       string `envconfig:"LOG_LEVEL" default:"info"` // debug, info, warn or error
}

// Load reads the configuration from the environment.
func Load() (Config, error) {
	var settings Config
	if err := envconfig.Process("recommend", &settings); err != nil {
		return Config{}, fmt.Errorf("load config: %w", err)
	}
	if err := settings.validate(); err != nil {
		return Config{}, err
	}
	return settings, nil
}

// validate rejects values that would make the service misbehave silently (a zero timeout,
// a breaker that trips on nothing or never closes).
func (settings Config) validate() error {
	if settings.RequestTimeout <= 0 {
		return fmt.Errorf("invalid RECOMMEND_REQUEST_TIMEOUT %s: must be positive", settings.RequestTimeout)
	}
	if settings.IndexTTL <= 0 {
		return fmt.Errorf("invalid RECOMMEND_INDEX_TTL %s: must be positive", settings.IndexTTL)
	}
	if settings.MaxConcurrentRanking < 1 {
		return fmt.Errorf("invalid RECOMMEND_MAX_CONCURRENT_RANKING %d: must be at least 1", settings.MaxConcurrentRanking)
	}
	if settings.MaxInFlight < 1 {
		return fmt.Errorf("invalid RECOMMEND_MAX_IN_FLIGHT %d: must be at least 1", settings.MaxInFlight)
	}
	if err := settings.Catalog.validate("RECOMMEND_CATALOG"); err != nil {
		return err
	}
	return settings.Users.validate("RECOMMEND_USERS")
}

func (dependency Dependency) validate(prefix string) error {
	switch {
	case dependency.Addr == "":
		return fmt.Errorf("missing %s_ADDR: the address of the service (host:port) is required", prefix)
	case dependency.Timeout <= 0:
		return fmt.Errorf("invalid %s_TIMEOUT %s: must be positive", prefix, dependency.Timeout)
	case dependency.BreakerMinRequests == 0:
		return fmt.Errorf("invalid %s_BREAKER_MIN_REQUESTS 0: must be at least 1", prefix)
	case dependency.BreakerFailureRatio <= 0 || dependency.BreakerFailureRatio > 1:
		return fmt.Errorf("invalid %s_BREAKER_FAILURE_RATIO %v: must be above 0 and at most 1", prefix, dependency.BreakerFailureRatio)
	case dependency.BreakerWindow <= 0:
		return fmt.Errorf("invalid %s_BREAKER_WINDOW %s: must be positive", prefix, dependency.BreakerWindow)
	case dependency.BreakerOpenTimeout <= 0:
		return fmt.Errorf("invalid %s_BREAKER_OPEN_TIMEOUT %s: must be positive", prefix, dependency.BreakerOpenTimeout)
	}
	return nil
}
