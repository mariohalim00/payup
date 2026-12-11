package migrate

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

func Run(ctx context.Context, pool *pgxpool.Pool, dir string) error {
	files, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read migrations directory: %w", err)
	}
	setup, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin migration setup: %w", err)
	}
	if _, err := setup.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('payup_schema_migrations'))`); err != nil {
		_ = setup.Rollback(ctx)
		return fmt.Errorf("lock migration setup: %w", err)
	}
	if _, err := setup.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			name TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
	`); err != nil {
		_ = setup.Rollback(ctx)
		return fmt.Errorf("create migration history: %w", err)
	}
	if err := setup.Commit(ctx); err != nil {
		return fmt.Errorf("commit migration setup: %w", err)
	}

	found := 0
	for _, file := range files {
		if file.IsDir() || filepath.Ext(file.Name()) != ".sql" {
			continue
		}
		found++
		tx, err := pool.Begin(ctx)
		if err != nil {
			return fmt.Errorf("begin migration %s: %w", file.Name(), err)
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('payup_schema_migrations'))`); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("lock migration %s: %w", file.Name(), err)
		}
		var applied bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE name=$1)`, file.Name()).Scan(&applied); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("check migration %s: %w", file.Name(), err)
		}
		if applied {
			_ = tx.Rollback(ctx)
			continue
		}
		source, err := os.ReadFile(filepath.Join(dir, file.Name()))
		if err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("read migration %s: %w", file.Name(), err)
		}
		if strings.TrimSpace(string(source)) == "" {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("migration %s is empty", file.Name())
		}
		if _, err := tx.Exec(ctx, string(source)); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("apply migration %s: %w", file.Name(), err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations(name) VALUES($1)`, file.Name()); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("record migration %s: %w", file.Name(), err)
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit migration %s: %w", file.Name(), err)
		}
		slog.Info("migration applied", "file", file.Name())
	}
	if found == 0 {
		return fmt.Errorf("no SQL migrations found in %s", dir)
	}
	return nil
}
