// Command seed loads sample data from the JSON fixtures into the service databases.
//
//	seed games [-file ../games_fixture.json]   loads games into the catalog database (CATALOG_DB_*)
//	seed users [-file ../users_fixture.json]   loads users and their shelves into the users database (USERS_DB_*)
//
// Both commands are idempotent, so they can be run repeatedly: games are upserted by id; users
// are upserted by id and the shelf of every user of the fixture is replaced as a whole (users
// that are not in the fixture are left alone). Connection settings are read from the same
// variables the services use.
//
//	go run . games -file ../games_fixture.json
package main

import (
	"fmt"
	"net"
	"net/url"
	"os"
)

const usage = "usage: seed games|users [-file path]"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "seed:", err)
		os.Exit(1)
	}
}

func run(arguments []string) error {
	if len(arguments) == 0 {
		return fmt.Errorf("missing command; %s", usage)
	}

	switch arguments[0] {
	case "games":
		return runGames(arguments[1:])
	case "users":
		return runUsers(arguments[1:])
	default:
		return fmt.Errorf("unknown command %q; %s", arguments[0], usage)
	}
}

// databaseURL builds the connection URL from the <service>_DB_* variables (CATALOG_DB_HOST,
// USERS_DB_HOST, ...), the same ones the service itself reads.
func databaseURL(servicePrefix string) (string, error) {
	hostKey, nameKey := servicePrefix+"_DB_HOST", servicePrefix+"_DB_NAME"
	userKey, passwordKey := servicePrefix+"_DB_USER", servicePrefix+"_DB_PASSWORD"
	host, name := os.Getenv(hostKey), os.Getenv(nameKey)
	user, password := os.Getenv(userKey), os.Getenv(passwordKey)

	for key, v := range map[string]string{hostKey: host, nameKey: name, userKey: user, passwordKey: password} {
		if v == "" {
			return "", fmt.Errorf("%s is required", key)
		}
	}

	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(user, password),
		Host:     net.JoinHostPort(host, envOr(servicePrefix+"_DB_PORT", "5432")),
		Path:     "/" + name,
		RawQuery: url.Values{"sslmode": {envOr(servicePrefix+"_DB_SSLMODE", "disable")}}.Encode(),
	}

	return u.String(), nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
