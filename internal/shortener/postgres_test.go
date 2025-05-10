package shortener

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// EN-US: Runs only with TEST_DATABASE_URL set (the CI starts a Postgres service for it).
// PT-BR: Roda só com TEST_DATABASE_URL definida (a CI sobe um serviço Postgres para isso).
func TestPostgresStore(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	// EN-US: Clean schema; migrating twice must work.
	// PT-BR: Schema limpo; migrar duas vezes precisa funcionar.
	if _, err := pool.Exec(ctx, "DROP TABLE IF EXISTS links"); err != nil {
		t.Fatal(err)
	}
	store := NewPostgresStore(pool)
	for range 2 {
		if err := store.Migrate(ctx); err != nil {
			t.Fatalf("migrate: %v", err)
		}
	}

	if _, err := store.Create(ctx, "abc1234", "https://example.com/"); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := store.Create(ctx, "abc1234", "https://example.com/other"); !errors.Is(err, ErrCodeTaken) {
		t.Fatalf("duplicate code: err = %v, want ErrCodeTaken", err)
	}

	for range 2 {
		url, err := store.Resolve(ctx, "abc1234")
		if err != nil || url != "https://example.com/" {
			t.Fatalf("resolve: %q, %v", url, err)
		}
	}
	if _, err := store.Resolve(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("resolve missing: err = %v, want ErrNotFound", err)
	}

	link, err := store.Get(ctx, "abc1234")
	if err != nil || link.Clicks != 2 {
		t.Fatalf("get: %+v, %v", link, err)
	}
	if _, err := store.Get(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get missing: err = %v, want ErrNotFound", err)
	}

	if _, err := store.Create(ctx, "zzz9999", "https://example.com/zero"); err != nil {
		t.Fatal(err)
	}
	top, err := store.Top(ctx, 10)
	if err != nil || len(top) != 2 || top[0].Code != "abc1234" {
		t.Fatalf("top: %+v, %v", top, err)
	}
	if err := store.Ping(ctx); err != nil {
		t.Fatalf("ping: %v", err)
	}
}
