package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"payup/internal/logging"
	"payup/internal/migrate"
	"payup/internal/store"
)

func main() {
	slog.SetDefault(logging.New(os.Getenv("APP_ENV"), os.Stdout))
	if err := run(); err != nil {
		slog.Error("migration failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		databaseURL = "postgres://postgres:postgres@localhost:5432/payup?sslmode=disable"
	}
	db, err := store.New(context.Background(), databaseURL)
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer db.Close()

	if err := migrate.Run(context.Background(), db.Pool, "migrations"); err != nil {
		return err
	}
	slog.Info("database migrations complete")
	return nil
}
