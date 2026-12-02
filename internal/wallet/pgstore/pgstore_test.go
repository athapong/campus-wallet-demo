package pgstore_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/athapong/campus-wallet-demo/internal/wallet"
	"github.com/athapong/campus-wallet-demo/internal/wallet/pgstore"
	"github.com/athapong/campus-wallet-demo/internal/wallet/pgstore/pgtest"
	"github.com/athapong/campus-wallet-demo/internal/wallet/storetest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

func newID() string { return uuid.NewV7().String() }

func harness(pool *pgxpool.Pool) storetest.Harness {
	return storetest.Harness{
		Store:    pgstore.New(pool),
		Snapshot: func(ctx context.Context) (storetest.State, error) { return snapshot(ctx, pool) },
	}
}

// snapshot reads the tables directly, not through the port, in one round trip.
func snapshot(ctx context.Context, pool *pgxpool.Pool) (storetest.State, error) {
	var s storetest.State
	b := &pgx.Batch{}
	b.Queue("SELECT id, kind, display_name, balance FROM accounts ORDER BY id").Query(func(rows pgx.Rows) (err error) {
		s.Accounts, err = pgx.CollectRows(rows, pgx.RowToStructByPos[wallet.Account])
		return err
	})
	b.Queue(`SELECT transaction_id::text, account_id, type, amount, coalesce(counterparty_id, ''), created_at
		FROM ledger_entries ORDER BY id`).Query(func(rows pgx.Rows) (err error) {
		s.Entries, err = pgx.CollectRows(rows, pgx.RowToStructByPos[wallet.Entry])
		return err
	})
	b.Queue("SELECT count(*) FROM idempotency_records").QueryRow(func(row pgx.Row) error {
		return row.Scan(&s.Records)
	})
	return s, pool.SendBatch(ctx, b).Close()
}

func TestPGStore_Rules(t *testing.T) {
	storetest.Run(t, func(t *testing.T) storetest.Harness { return harness(pgtest.DB(t)) })
}

func balances(t *testing.T, pool *pgxpool.Pool) map[wallet.AccountID]wallet.Satang {
	t.Helper()
	s, err := snapshot(context.Background(), pool)
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	out := make(map[wallet.AccountID]wallet.Satang, len(s.Accounts))
	for _, a := range s.Accounts {
		out[a.ID] = a.Balance
	}
	return out
}

// TestPG_SeedIdempotent migrates an empty database twice at once and once
// more, then runs the shared seed rule on it: seven accounts once each, at 0,
// and a balance kept across seeding.
func TestPG_SeedIdempotent(t *testing.T) {
	ctx := context.Background()
	pool := pgtest.EmptyDB(t)

	errs := make(chan error, 2)
	for range 2 {
		go func() { errs <- pgstore.Migrate(ctx, pool) }()
	}
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatalf("concurrent Migrate: %v", err)
		}
	}
	if err := pgstore.Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate again: %v", err)
	}
	var versions, distinct int
	if err := pool.QueryRow(ctx, "SELECT count(*), count(DISTINCT version) FROM schema_migrations").Scan(&versions, &distinct); err != nil {
		t.Fatalf("read schema_migrations: %v", err)
	}
	files, err := os.ReadDir("migrations")
	if err != nil {
		t.Fatalf("list migrations: %v", err)
	}
	if versions != len(files) || distinct != versions {
		t.Errorf("schema_migrations has %d rows (%d distinct), want one per file (%d)", versions, distinct, len(files))
	}

	storetest.RunRule(t, "Seed_KeepsBalances", func(*testing.T) storetest.Harness { return harness(pool) })
	got := balances(t, pool)
	if len(got) != len(wallet.SeedAccounts) {
		t.Errorf("%d accounts after seeding three times, want %d", len(got), len(wallet.SeedAccounts))
	}
}

func TestDSN(t *testing.T) {
	for _, tc := range []struct {
		env        map[string]string
		host, port string
	}{
		{map[string]string{"POSTGRES_USER": "wallet", "POSTGRES_PASSWORD": "a@b/c:d", "POSTGRES_DB": "campus"}, "localhost", "5432"},
		{map[string]string{"POSTGRES_USER": "u", "POSTGRES_PASSWORD": "p", "POSTGRES_DB": "d", "DB_HOST": "db", "DB_PORT": "6543"}, "db", "6543"},
	} {
		dsn := pgstore.DSN(func(k string) string { return tc.env[k] })
		cfg, err := pgx.ParseConfig(dsn)
		if err != nil {
			t.Fatalf("parse DSN for %v: %v", tc.env["POSTGRES_USER"], err)
		}
		if cfg.User != tc.env["POSTGRES_USER"] || cfg.Password != tc.env["POSTGRES_PASSWORD"] ||
			cfg.Database != tc.env["POSTGRES_DB"] || cfg.Host != tc.host || fmt.Sprint(cfg.Port) != tc.port {
			t.Errorf("DSN for user %s: got user %s, db %s, host %s:%d", tc.env["POSTGRES_USER"], cfg.User, cfg.Database, cfg.Host, cfg.Port)
		}
	}
}
