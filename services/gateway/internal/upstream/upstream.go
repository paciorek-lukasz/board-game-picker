// Package upstream connects the gateway to the services behind it. A call has a timeout, a read
// that met a busy service is repeated, and a circuit breaker stops calls to a service that keeps
// failing, so that the gateway does not wait on a dead dependency (ADR 0004).
package upstream

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// Settings configure the connection to one service.
type Settings struct {
	Address     string        // host:port of the gRPC server
	CallTimeout time.Duration // limit of one call, retries included
	Breaker     BreakerSettings
	// ReadMethods are the calls that change nothing (full names, see ReadMethodsOf). Only they are
	// repeated: a write that was refused as too busy is safe to repeat too, but nothing in the
	// gateway needs it yet.
	ReadMethods []string
}

// BreakerSettings configure the circuit breaker.
type BreakerSettings struct {
	MinRequests  uint32        // the breaker never opens on fewer calls than this in the window
	FailureRatio float64       // opens when failed/all calls in the window reaches it (0-1)
	Window       time.Duration // while closed, the counters are cleared this often
	OpenTimeout  time.Duration // how long the breaker stays open before it lets a trial call through
}

// ReadMethodsOf names the given methods of a service the way gRPC does: "/package.Service/Method".
func ReadMethodsOf(service grpc.ServiceDesc, methods ...string) []string {
	fullNames := make([]string, 0, len(methods))
	for _, method := range methods {
		fullNames = append(fullNames, "/"+service.ServiceName+"/"+method)
	}
	return fullNames
}

// Dial prepares the connection to the service called name (used in logs). The connection is
// established lazily, so the service does not have to be running yet. extraDialOptions come last
// and can override the defaults (used by tests).
func Dial(name string, settings Settings, logger *slog.Logger, extraDialOptions ...grpc.DialOption) (*grpc.ClientConn, error) {
	serviceConfig, err := retryServiceConfig(settings.ReadMethods)
	if err != nil {
		return nil, err
	}
	dialOptions := append([]grpc.DialOption{
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultServiceConfig(serviceConfig),
		grpc.WithChainUnaryInterceptor(callThroughBreaker(name, settings, logger)),
	}, extraDialOptions...)

	connection, err := grpc.NewClient(settings.Address, dialOptions...)
	if err != nil {
		return nil, fmt.Errorf("create client of %s at %s: %w", name, settings.Address, err)
	}
	return connection, nil
}

// retryServiceConfig makes gRPC repeat a read when the service was too busy to take it
// (ResourceExhausted, answered before anything is done): at most 3 attempts, 100 ms apart with
// the jitter gRPC adds. Unavailable is not repeated: the services repeat their own reads of their
// dependencies, and repeating on both levels multiplies the load just when something is failing.
func retryServiceConfig(readMethods []string) (string, error) {
	type methodName struct {
		Service string `json:"service"`
		Method  string `json:"method"`
	}
	type methodConfig struct {
		Name        []methodName   `json:"name"`
		RetryPolicy map[string]any `json:"retryPolicy"`
	}
	var configs []methodConfig
	for _, fullName := range readMethods {
		service, method, err := splitFullMethodName(fullName)
		if err != nil {
			return "", err
		}
		configs = append(configs, methodConfig{
			Name: []methodName{{Service: service, Method: method}},
			RetryPolicy: map[string]any{
				"maxAttempts":          3,
				"initialBackoff":       "0.1s",
				"maxBackoff":           "0.1s",
				"backoffMultiplier":    1,
				"retryableStatusCodes": []string{"RESOURCE_EXHAUSTED"},
			},
		})
	}
	encoded, err := json.Marshal(map[string]any{"methodConfig": configs})
	if err != nil {
		return "", fmt.Errorf("encode the retry configuration: %w", err)
	}
	return string(encoded), nil
}

func splitFullMethodName(fullName string) (service, method string, err error) {
	separator := strings.LastIndex(fullName, "/")
	if !strings.HasPrefix(fullName, "/") || separator < 2 || separator == len(fullName)-1 {
		return "", "", fmt.Errorf("invalid method name %q: want /package.Service/Method", fullName)
	}
	return fullName[1:separator], fullName[separator+1:], nil
}
