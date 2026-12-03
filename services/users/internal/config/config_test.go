package config

import (
	"net/url"
	"os"
	"strings"
	"testing"
)

// setRequiredDatabaseSettings sets the USERS_* variables that have no default.
func setRequiredDatabaseSettings(t *testing.T) {
	t.Helper()
	t.Setenv("USERS_DB_HOST", "db.internal")
	t.Setenv("USERS_DB_NAME", "users")
	t.Setenv("USERS_DB_USER", "users")
	t.Setenv("USERS_DB_PASSWORD", "secret")
}

func TestLoadConfig_AppliesDefaults(t *testing.T) {
	setRequiredDatabaseSettings(t)

	got, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got.DBPort != "5432" || got.DBSSLMode != "disable" || got.GRPCAddr != ":50052" ||
		got.GRPCReflection || got.LogLevel != "info" {
		t.Errorf("config = %+v, want port 5432, sslmode disable, addr :50052, reflection off, level info", got)
	}
}

func TestLoadConfig_ReadsEveryValueFromTheEnvironment(t *testing.T) {
	setRequiredDatabaseSettings(t)
	t.Setenv("USERS_DB_PORT", "6543")
	t.Setenv("USERS_DB_SSLMODE", "require")
	t.Setenv("USERS_GRPC_ADDR", ":9000")
	t.Setenv("USERS_GRPC_REFLECTION", "true")
	t.Setenv("USERS_LOG_LEVEL", "debug")

	got, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got.DBHost != "db.internal" || got.DBPort != "6543" || got.DBSSLMode != "require" ||
		got.GRPCAddr != ":9000" || !got.GRPCReflection || got.LogLevel != "debug" {
		t.Errorf("config = %+v, want every value from the environment", got)
	}
}

func TestLoadConfig_FailsWithoutRequiredSettings(t *testing.T) {
	for _, missing := range []string{"USERS_DB_HOST", "USERS_DB_NAME", "USERS_DB_USER", "USERS_DB_PASSWORD"} {
		t.Run(missing, func(t *testing.T) {
			setRequiredDatabaseSettings(t)
			os.Unsetenv(missing) // t.Setenv above restores the variable when the test ends

			_, err := Load()

			if err == nil || !strings.Contains(err.Error(), strings.TrimPrefix(missing, "USERS_")) {
				t.Errorf("err = %v, want an error that names the missing setting", err)
			}
		})
	}
}

func TestConfig_DatabaseURL_EscapesSpecialCharacters(t *testing.T) {
	settings := Config{
		DBHost: "db.internal", DBPort: "5432", DBName: "users", DBUser: "us er", DBPassword: "p@ss:w/rd?#", DBSSLMode: "disable",
	}

	parsed, err := url.Parse(settings.DatabaseURL())
	if err != nil {
		t.Fatalf("DatabaseURL is not a valid URL: %v", err)
	}

	password, _ := parsed.User.Password()
	if parsed.Host != "db.internal:5432" || parsed.Path != "/users" || parsed.User.Username() != "us er" ||
		password != "p@ss:w/rd?#" || parsed.Query().Get("sslmode") != "disable" {
		t.Errorf("parsed %q = host %q, path %q, user %q, password %q; want the values unchanged after parsing",
			settings.DatabaseURL(), parsed.Host, parsed.Path, parsed.User.Username(), password)
	}
}
