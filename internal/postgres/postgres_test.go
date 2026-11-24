package postgres

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

func testDB(t *testing.T) *Database {
	t.Helper()
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TEST_POSTGRES_DSN to run PostgreSQL integration tests")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	logger := slog.New(slog.DiscardHandler)
	admin, err := New(ctx, dsn, logger)
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}
	t.Cleanup(func() {
		if err := admin.Close(); err != nil {
			t.Errorf("close admin db: %v", err)
		}
	})
	schema := "postgres_test_" + strings.ReplaceAll(uuid.NewV7().String(), "-", "")
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.pool.ExecContext(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatalf("CREATE SCHEMA %s error: %v", quoted, err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := admin.pool.ExecContext(ctx, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Errorf("clean up test schema: %v", err)
		}
	})
	config, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("pgx.ParseConfig() error: %v", err)
	}
	config.RuntimeParams["search_path"] = schema
	db := &Database{pool: stdlib.OpenDB(*config), logger: logger}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close test db: %v", err)
		}
	})
	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("Migrate() error: %v", err)
	}
	return db
}

func TestMigrateIsIdempotent(t *testing.T) {
	db := testDB(t)

	if err := db.Migrate(t.Context()); err != nil {
		t.Fatalf("second Migrate() error: %v", err)
	}
}

func TestTransactionRollsBack(t *testing.T) {
	db := testDB(t)
	errBoom := errors.New("boom")

	err := db.runInTx(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(t.Context(), `INSERT INTO products (id, name) VALUES ($1, 'rolled-back')`, uuid.NewV7().String())
		if err != nil {
			return err
		}
		return errBoom
	})
	if !errors.Is(err, errBoom) {
		t.Fatalf("runInTx() error = %v, want %v", err, errBoom)
	}

	var count int
	if err := db.pool.QueryRowContext(t.Context(), `SELECT count(*) FROM products`).Scan(&count); err != nil {
		t.Fatalf("count products: %v", err)
	}
	if count != 0 {
		t.Errorf("products count = %d, want 0", count)
	}
}
