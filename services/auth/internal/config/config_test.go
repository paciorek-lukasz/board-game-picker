package config

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"strings"
	"testing"
)

func privateKeyPEM(t *testing.T, privateKey any) string {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
}

// setRequiredEnvironment sets everything without a default and returns the generated key.
func setRequiredEnvironment(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	_, privateKey, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{
		"AUTH_DB_HOST": "localhost", "AUTH_DB_NAME": "auth", "AUTH_DB_USER": "auth", "AUTH_DB_PASSWORD": "p@ss word",
		"AUTH_USERS_ADDR": "localhost:50052", "AUTH_JWT_PRIVATE_KEY": privateKeyPEM(t, privateKey),
	} {
		t.Setenv(name, value)
	}
	return privateKey
}

func TestLoad_ReadsTheKeyAndTheDefaults(t *testing.T) {
	privateKey := setRequiredEnvironment(t)

	settings, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	loadedKey, err := settings.PrivateKey()
	if err != nil || !loadedKey.Equal(privateKey) {
		t.Errorf("PrivateKey: %v", err)
	}
	// the defaults of the service
	if settings.GRPCAddr != ":50054" || settings.MaxInFlight != 100 || settings.MaxConcurrentHashing != 1 || settings.GRPCReflection {
		t.Errorf("defaults: %q, %d in flight, %d hashing, reflection %v",
			settings.GRPCAddr, settings.MaxInFlight, settings.MaxConcurrentHashing, settings.GRPCReflection)
	}
	if want := "postgres://auth:p%40ss%20word@localhost:5432/auth?sslmode=disable"; settings.DatabaseURL() != want {
		t.Errorf("DatabaseURL = %q, want %q", settings.DatabaseURL(), want)
	}
}

func TestLoad_NamesTheWrongVariable(t *testing.T) {
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct{ variable, value string }{
		{"AUTH_JWT_PRIVATE_KEY", "not-a-pem-secret"},
		{"AUTH_JWT_PRIVATE_KEY", "-----BEGIN PRIVATE KEY-----\nc2VjcmV0\n-----END PRIVATE KEY-----\n"},
		{"AUTH_JWT_PRIVATE_KEY", privateKeyPEM(t, rsaKey)},
		{"AUTH_MAX_IN_FLIGHT", "0"},
		{"AUTH_MAX_CONCURRENT_HASHING", "0"},
		{"AUTH_USERS_TIMEOUT", "0s"},
		{"AUTH_USERS_BREAKER_MIN_REQUESTS", "0"},
		{"AUTH_USERS_BREAKER_FAILURE_RATIO", "1.5"},
		{"AUTH_USERS_BREAKER_WINDOW", "0s"},
		{"AUTH_USERS_BREAKER_OPEN_TIMEOUT", "-1s"},
	}
	for _, testCase := range tests {
		t.Run(testCase.variable, func(t *testing.T) {
			setRequiredEnvironment(t)
			t.Setenv(testCase.variable, testCase.value)

			_, err := Load()

			if err == nil || !strings.Contains(err.Error(), testCase.variable) {
				t.Fatalf("err = %v, want one that names %s", err, testCase.variable)
			}
			if testCase.variable == "AUTH_JWT_PRIVATE_KEY" && strings.Contains(err.Error(), testCase.value) {
				t.Error("the error repeats the key")
			}
		})
	}
}

func TestLoad_RequiresTheVariablesWithoutADefault(t *testing.T) {
	setRequiredEnvironment(t)
	t.Setenv("AUTH_JWT_PRIVATE_KEY", "")

	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "AUTH_JWT_PRIVATE_KEY") {
		t.Errorf("err = %v", err)
	}
}

func TestLoadSeed_NeedsBothPasswordsButNoSigningKey(t *testing.T) {
	setRequiredEnvironment(t)
	t.Setenv("AUTH_JWT_PRIVATE_KEY", "")
	t.Setenv("AUTH_SEED_DEMO_PASSWORD", "demo-password-for-tests")
	t.Setenv("AUTH_SEED_ADMIN_PASSWORD", "admin-password-for-tests")

	settings, err := LoadSeed()
	if err != nil {
		t.Fatalf("LoadSeed: %v", err)
	}
	if settings.DemoPassword != "demo-password-for-tests" || settings.AdminPassword != "admin-password-for-tests" || settings.DBName != "auth" {
		t.Errorf("settings not read: %+v", settings.Database.DBName)
	}

	t.Setenv("AUTH_SEED_ADMIN_PASSWORD", "")
	if _, err := LoadSeed(); err == nil || !strings.Contains(err.Error(), "AUTH_SEED_ADMIN_PASSWORD") {
		t.Errorf("err = %v", err)
	}
}
