package postgres_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bostud/zapys/apps/api/internal/platform/postgres"
	"github.com/bostud/zapys/apps/api/internal/testinfra"
)

func txSetup(t *testing.T) (*pgxpool.Pool, *postgres.TxManager) {
	t.Helper()
	url, _ := testinfra.Postgres(t)
	pool, err := postgres.NewPool(context.Background(), url, 4)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(context.Background(), "CREATE TABLE marks (v int)"); err != nil {
		t.Fatal(err)
	}
	return pool, postgres.NewTxManager(pool)
}

func mark(ctx context.Context, pool *pgxpool.Pool, v int) error {
	_, err := postgres.Conn(ctx, pool).Exec(ctx, "INSERT INTO marks VALUES ($1)", v)
	return err
}

func marks(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM marks").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestTx(t *testing.T) {
	pool, tx := txSetup(t)
	ctx := context.Background()

	t.Run("commits", func(t *testing.T) {
		if err := tx.WithinTx(ctx, func(ctx context.Context) error { return mark(ctx, pool, 1) }); err != nil {
			t.Fatal(err)
		}
		if got := marks(t, pool); got != 1 {
			t.Fatalf("rows = %d, want 1", got)
		}
	})

	t.Run("an error rolls back and is returned", func(t *testing.T) {
		boom := errors.New("boom")
		err := tx.WithinTx(ctx, func(ctx context.Context) error {
			if err := mark(ctx, pool, 2); err != nil {
				return err
			}
			return boom
		})
		if !errors.Is(err, boom) {
			t.Fatalf("err = %v, want boom", err)
		}
		if got := marks(t, pool); got != 1 {
			t.Fatalf("rows = %d, want 1 (rolled back)", got)
		}
	})

	t.Run("a panic rolls back and propagates", func(t *testing.T) {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal("panic swallowed")
				}
			}()
			_ = tx.WithinTx(ctx, func(ctx context.Context) error {
				_ = mark(ctx, pool, 3)
				panic("boom")
			})
		}()
		if got := marks(t, pool); got != 1 {
			t.Fatalf("rows = %d, want 1 (rolled back)", got)
		}
	})

	t.Run("Conn is the transaction inside and the pool outside", func(t *testing.T) {
		if _, ok := postgres.Conn(ctx, pool).(*pgxpool.Pool); !ok {
			t.Fatal("outside a transaction Conn should be the pool")
		}
		_ = tx.WithinTx(ctx, func(ctx context.Context) error {
			if _, ok := postgres.Conn(ctx, pool).(pgx.Tx); !ok {
				t.Error("inside WithinTx Conn should be the transaction")
			}
			return nil
		})
	})

	t.Run("a nested WithinTx reuses the outer transaction", func(t *testing.T) {
		boom := errors.New("outer fails")
		err := tx.WithinTx(ctx, func(ctx context.Context) error {
			outer := postgres.Conn(ctx, pool)
			if err := tx.WithinTx(ctx, func(ctx context.Context) error {
				if postgres.Conn(ctx, pool) != outer {
					t.Error("inner WithinTx opened another transaction")
				}
				return mark(ctx, pool, 4)
			}); err != nil {
				return err
			}
			return boom
		})
		if !errors.Is(err, boom) {
			t.Fatalf("err = %v", err)
		}
		if got := marks(t, pool); got != 1 {
			t.Fatalf("rows = %d, want 1 (inner work rolled back with the outer)", got)
		}
	})
}
