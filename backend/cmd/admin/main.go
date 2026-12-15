package main

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"payup/internal/auth"
	"payup/internal/store"
)

func main() {
	if len(os.Args) != 3 || os.Args[1] != "reset-password" {
		fmt.Fprintln(os.Stderr, "usage: admin reset-password <email>")
		os.Exit(2)
	}
	if err := resetPassword(os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// resetPassword prints a one-time sign-in link (15 minutes) for an existing account.
func resetPassword(rawEmail string) error {
	email, err := auth.NormalizeEmail(rawEmail)
	if err != nil {
		return err
	}
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		databaseURL = "postgres://postgres:postgres@localhost:5432/payup?sslmode=disable"
	}
	ctx := context.Background()
	db, err := store.New(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer db.Close()
	if _, _, err := db.AccountWithPasswordHash(ctx, email); err != nil {
		return fmt.Errorf("no account for %s", email)
	}
	token, tokenHash, err := auth.NewToken()
	if err != nil {
		return err
	}
	if _, err := db.RequestMagicLink(ctx, email, tokenHash, time.Now().Add(15*time.Minute)); err != nil {
		return err
	}
	baseURL := strings.TrimRight(os.Getenv("APP_BASE_URL"), "/")
	if baseURL == "" {
		baseURL = "http://localhost:5173"
	}
	query := url.Values{"token": {token}, "next": {"/"}}
	fmt.Println(baseURL + "/login?" + query.Encode())
	return nil
}
