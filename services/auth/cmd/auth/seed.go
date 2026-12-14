package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/config"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/limiter"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/password"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/repository/postgres"
	"github.com/paciorek-lukasz/board-game-picker/services/auth/internal/seed"
)

func runSubcommand(name string, arguments []string) error {
	if name != "seed" {
		return fmt.Errorf("unknown command %q (only seed; no arguments runs the server)", name)
	}

	flags := flag.NewFlagSet("seed", flag.ContinueOnError)
	fixturePath := flags.String("file", "", "users fixture (fixtures/users_fixture.json)")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	if *fixturePath == "" || flags.NArg() > 0 {
		return fmt.Errorf("usage: auth seed -file <users fixture>")
	}
	return runSeed(*fixturePath)
}

func runSeed(fixturePath string) error {
	settings, err := config.LoadSeed()
	if err != nil {
		return err
	}
	fixture, err := os.Open(fixturePath)
	if err != nil {
		return err
	}
	defer fixture.Close()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := connectToDatabase(ctx, settings.DatabaseURL())
	if err != nil {
		return err
	}
	defer pool.Close()

	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	users, err := newUsersClient(settings.UsersConnection, logger)
	if err != nil {
		return err
	}
	defer users.Close()

	accounts, err := seed.Run(ctx, fixture, seed.Passwords{Demo: settings.DemoPassword, Admin: settings.AdminPassword},
		postgres.NewPostgresRepository(pool), users, password.NewHasher(limiter.New(1)))
	if err != nil {
		return err
	}
	logger.Info("seeded", "demoAccounts", accounts, "admin", seed.AdminUsername)
	return nil
}
