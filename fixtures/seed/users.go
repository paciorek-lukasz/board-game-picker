package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
)

// runUsers loads the users fixture into the users database.
func runUsers(arguments []string) error {
	flags := flag.NewFlagSet("users", flag.ExitOnError)
	file := flags.String("file", "../users_fixture.json", "path to the users fixture")
	_ = flags.Parse(arguments)

	dbURL, err := databaseURL("USERS")
	if err != nil {
		return err
	}

	fixture, err := os.Open(*file)
	if err != nil {
		return fmt.Errorf("open fixture: %w", err)
	}
	defer fixture.Close()

	users, err := parseUsers(fixture)
	if err != nil {
		return fmt.Errorf("parse %s: %w", *file, err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	conn, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer conn.Close(context.Background())

	start := time.Now()
	if err := loadUsers(ctx, conn, users); err != nil {
		return err
	}

	var totalUsers, totalShelfItems int
	if err := conn.QueryRow(ctx, `select (select count(*) from users), (select count(*) from shelf_items)`).
		Scan(&totalUsers, &totalShelfItems); err != nil {
		return fmt.Errorf("count rows: %w", err)
	}

	fmt.Printf("seeded %d users from %s in %s (tables now have %d users and %d shelf items)\n",
		len(users), *file, time.Since(start).Round(time.Millisecond), totalUsers, totalShelfItems)

	return nil
}
