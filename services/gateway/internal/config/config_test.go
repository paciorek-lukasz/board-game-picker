package config

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net/netip"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

// setRequiredEnvironment sets everything that has no default.
func setRequiredEnvironment(t *testing.T) {
	t.Helper()
	t.Setenv("GATEWAY_CATALOG_ADDR", "catalog:50051")
	t.Setenv("GATEWAY_RECOMMENDGAME_ADDR", "recommendgame:50053")
	t.Setenv("GATEWAY_AUTH_ADDR", "auth:50054")
	t.Setenv("GATEWAY_USERS_ADDR", "users:50052")
	t.Setenv("GATEWAY_JWT_PUBLIC_KEY", publicKeyPEM(t, generatedPublicKey(t)))
}

func generatedPublicKey(t *testing.T) ed25519.PublicKey {
	t.Helper()
	publicKey, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return publicKey
}

func publicKeyPEM(t *testing.T, publicKey any) string {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(publicKey)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
}

func TestLoad_UsesTheDefaultsWhenOnlyTheRequiredValuesAreSet(t *testing.T) {
	setRequiredEnvironment(t)

	publicKey := generatedPublicKey(t)
	t.Setenv("GATEWAY_JWT_PUBLIC_KEY", publicKeyPEM(t, publicKey))

	settings, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	want := Config{
		HTTPAddr: ":8080", MaxInFlight: 100, LogLevel: "info", CookieSecure: true,
		CatalogAddr: "catalog:50051", RecommendGameAddr: "recommendgame:50053", AuthAddr: "auth:50054", UsersAddr: "users:50052",
		JWTPublicKey: publicKeyPEM(t, publicKey),
		CallTimeout:  4 * time.Second, RequestTimeout: 8 * time.Second,
		BreakerMinRequests: 5, BreakerFailureRatio: 0.6, BreakerWindow: 30 * time.Second, BreakerOpenTimeout: 30 * time.Second,
		LoginRatePerMinute: 10, RequestRatePerMinute: 120, AccountRatePerMinute: 600, RateLimitMaxKeys: 10000,
	}
	if !reflect.DeepEqual(settings, want) {
		t.Errorf("settings = %+v, want %+v", settings, want)
	}
}

func TestLoad_ReadsTheEnvironment(t *testing.T) {
	setRequiredEnvironment(t)
	t.Setenv("GATEWAY_HTTP_ADDR", "127.0.0.1:9000")
	t.Setenv("GATEWAY_MAX_IN_FLIGHT", "50")
	t.Setenv("GATEWAY_LOG_LEVEL", "debug")
	t.Setenv("GATEWAY_COOKIE_SECURE", "false")
	t.Setenv("GATEWAY_CALL_TIMEOUT", "1s")
	t.Setenv("GATEWAY_REQUEST_TIMEOUT", "3s")
	t.Setenv("GATEWAY_BREAKER_MIN_REQUESTS", "10")
	t.Setenv("GATEWAY_BREAKER_FAILURE_RATIO", "0.5")
	t.Setenv("GATEWAY_BREAKER_WINDOW", "1m")
	t.Setenv("GATEWAY_BREAKER_OPEN_TIMEOUT", "10s")
	t.Setenv("GATEWAY_LOGIN_RATE_PER_MINUTE", "5")
	t.Setenv("GATEWAY_REQUEST_RATE_PER_MINUTE", "60")
	t.Setenv("GATEWAY_ACCOUNT_RATE_PER_MINUTE", "300")
	t.Setenv("GATEWAY_RATE_LIMIT_MAX_KEYS", "500")
	t.Setenv("GATEWAY_TRUSTED_PROXIES", "10.42.0.0/16, 192.168.1.1/32")

	settings, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	want := Config{
		HTTPAddr: "127.0.0.1:9000", MaxInFlight: 50, LogLevel: "debug", CookieSecure: false,
		CatalogAddr: "catalog:50051", RecommendGameAddr: "recommendgame:50053", AuthAddr: "auth:50054", UsersAddr: "users:50052",
		JWTPublicKey: settings.JWTPublicKey,
		CallTimeout:  time.Second, RequestTimeout: 3 * time.Second,
		BreakerMinRequests: 10, BreakerFailureRatio: 0.5, BreakerWindow: time.Minute, BreakerOpenTimeout: 10 * time.Second,
		LoginRatePerMinute: 5, RequestRatePerMinute: 60, AccountRatePerMinute: 300, RateLimitMaxKeys: 500,
		TrustedProxies: []string{"10.42.0.0/16", "192.168.1.1/32"},
	}
	if !reflect.DeepEqual(settings, want) {
		t.Errorf("settings = %+v, want %+v", settings, want)
	}
}

func TestLoad_RejectsAMissingServiceAddress(t *testing.T) {
	for _, variable := range []string{"GATEWAY_CATALOG_ADDR", "GATEWAY_RECOMMENDGAME_ADDR", "GATEWAY_AUTH_ADDR", "GATEWAY_USERS_ADDR", "GATEWAY_JWT_PUBLIC_KEY"} {
		t.Run(variable, func(t *testing.T) {
			setRequiredEnvironment(t)
			t.Setenv(variable, "") // makes the test restore the variable afterwards
			if err := os.Unsetenv(variable); err != nil {
				t.Fatal(err)
			}

			_, err := Load()

			// the library names the key without the prefix
			if keyName := strings.TrimPrefix(variable, "GATEWAY_"); err == nil || !strings.Contains(err.Error(), keyName) {
				t.Errorf("error = %v, want one that mentions %s", err, keyName)
			}
		})
	}
}

func TestLoad_RejectsAnInvalidValueAndNamesTheVariable(t *testing.T) {
	testCases := []struct {
		name     string
		variable string
		value    string
	}{
		{"zero requests in flight", "GATEWAY_MAX_IN_FLIGHT", "0"},
		{"negative requests in flight", "GATEWAY_MAX_IN_FLIGHT", "-5"},
		{"requests in flight that are not a number", "GATEWAY_MAX_IN_FLIGHT", "many"},
		{"zero call timeout", "GATEWAY_CALL_TIMEOUT", "0s"},
		{"negative request timeout", "GATEWAY_REQUEST_TIMEOUT", "-1s"},
		{"timeout without a unit", "GATEWAY_CALL_TIMEOUT", "4"},
		{"zero breaker minimum of requests", "GATEWAY_BREAKER_MIN_REQUESTS", "0"},
		{"breaker failure ratio of zero", "GATEWAY_BREAKER_FAILURE_RATIO", "0"},
		{"breaker failure ratio above one", "GATEWAY_BREAKER_FAILURE_RATIO", "1.5"},
		{"zero breaker window", "GATEWAY_BREAKER_WINDOW", "0s"},
		{"zero breaker open timeout", "GATEWAY_BREAKER_OPEN_TIMEOUT", "0s"},
		{"zero login rate", "GATEWAY_LOGIN_RATE_PER_MINUTE", "0"},
		{"zero request rate", "GATEWAY_REQUEST_RATE_PER_MINUTE", "0"},
		{"negative account rate", "GATEWAY_ACCOUNT_RATE_PER_MINUTE", "-1"},
		{"zero tracked keys", "GATEWAY_RATE_LIMIT_MAX_KEYS", "0"},
		{"a proxy that is not a network", "GATEWAY_TRUSTED_PROXIES", "10.42.0.1"},
		{"a proxy that is not an address at all", "GATEWAY_TRUSTED_PROXIES", "the-ingress"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			setRequiredEnvironment(t)
			t.Setenv(testCase.variable, testCase.value)

			_, err := Load()

			if err == nil {
				t.Fatal("want an error, got none")
			}
			if !strings.Contains(err.Error(), testCase.variable) {
				t.Errorf("error %q does not mention %s", err, testCase.variable)
			}
		})
	}
}

func TestLoad_RejectsACallTimeoutLongerThanTheRequestTimeout(t *testing.T) {
	setRequiredEnvironment(t)
	t.Setenv("GATEWAY_CALL_TIMEOUT", "10s")
	t.Setenv("GATEWAY_REQUEST_TIMEOUT", "8s")

	_, err := Load()

	if err == nil || !strings.Contains(err.Error(), "GATEWAY_CALL_TIMEOUT") {
		t.Errorf("error = %v, want one that mentions GATEWAY_CALL_TIMEOUT", err)
	}
}

func TestLoad_ParsesThePublicKey(t *testing.T) {
	publicKey := generatedPublicKey(t)
	setRequiredEnvironment(t)
	t.Setenv("GATEWAY_JWT_PUBLIC_KEY", publicKeyPEM(t, publicKey))
	settings, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	got, err := settings.PublicKey()

	if err != nil || !got.Equal(publicKey) {
		t.Errorf("PublicKey() = %v, %v, want the key of the PEM", got, err)
	}
}

func TestLoad_RejectsAPublicKeyThatIsNotAnEd25519PublicKey(t *testing.T) {
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	privateKeyDER, err := x509.MarshalPKCS8PrivateKey(rsaKey)
	if err != nil {
		t.Fatal(err)
	}
	testCases := []struct {
		name  string
		value string
	}{
		{"not a PEM", "not a key at all"},
		{"an RSA public key", publicKeyPEM(t, &rsaKey.PublicKey)},
		{"a private key given by mistake", string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateKeyDER}))},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			setRequiredEnvironment(t)
			t.Setenv("GATEWAY_JWT_PUBLIC_KEY", testCase.value)

			_, err := Load()

			if err == nil || !strings.Contains(err.Error(), "GATEWAY_JWT_PUBLIC_KEY") {
				t.Fatalf("error = %v, want one that mentions GATEWAY_JWT_PUBLIC_KEY", err)
			}
			if strings.Contains(err.Error(), testCase.value) && testCase.value != "" {
				t.Error("the error repeats the value of the variable")
			}
		})
	}
}

func TestLoad_ParsesTheTrustedProxies(t *testing.T) {
	setRequiredEnvironment(t)
	t.Setenv("GATEWAY_TRUSTED_PROXIES", "10.42.0.0/16,fd00::/8")
	settings, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	got := settings.TrustedProxyNetworks()

	want := []netip.Prefix{netip.MustParsePrefix("10.42.0.0/16"), netip.MustParsePrefix("fd00::/8")}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("TrustedProxyNetworks() = %v, want %v", got, want)
	}
}

func TestLoad_TrustsNoProxyByDefault(t *testing.T) {
	setRequiredEnvironment(t)
	settings, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	if got := settings.TrustedProxyNetworks(); len(got) != 0 {
		t.Errorf("TrustedProxyNetworks() = %v, want none", got)
	}
}

func TestLoad_TreatsAnEmptyTrustedProxiesVariableAsNoProxy(t *testing.T) {
	setRequiredEnvironment(t)
	t.Setenv("GATEWAY_TRUSTED_PROXIES", "") // the Kubernetes manifest sets it to nothing on purpose
	settings, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	if got := settings.TrustedProxyNetworks(); len(got) != 0 {
		t.Errorf("TrustedProxyNetworks() = %v, want none", got)
	}
}
