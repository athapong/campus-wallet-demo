package pgstore_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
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

// snapshot reads the tables directly, not through the port.
func snapshot(ctx context.Context, pool *pgxpool.Pool) (storetest.State, error) {
	var s storetest.State
	rows, err := pool.Query(ctx, "SELECT id, kind, display_name, balance FROM accounts ORDER BY id")
	if err != nil {
		return s, err
	}
	s.Accounts, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (wallet.Account, error) {
		var a wallet.Account
		return a, r.Scan(&a.ID, &a.Kind, &a.Name, &a.Balance)
	})
	if err != nil {
		return s, err
	}
	rows, err = pool.Query(ctx, `SELECT transaction_id::text, account_id, type, amount, coalesce(counterparty_id, ''), created_at
		FROM ledger_entries ORDER BY id`)
	if err != nil {
		return s, err
	}
	s.Entries, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (wallet.Entry, error) {
		var e wallet.Entry
		return e, r.Scan(&e.TransactionID, &e.Account, &e.Type, &e.Amount, &e.Counterparty, &e.CreatedAt)
	})
	if err != nil {
		return s, err
	}
	return s, pool.QueryRow(ctx, "SELECT count(*) FROM idempotency_records").Scan(&s.Records)
}

func TestPGStore_Rules(t *testing.T) {
	storetest.Run(t, func(t *testing.T) storetest.Harness { return harness(pgtest.DB(t)) })
}

func balances(t *testing.T, pool *pgxpool.Pool) map[wallet.AccountID]wallet.Satang {
	t.Helper()
	rows, err := pool.Query(context.Background(), "SELECT id, balance FROM accounts")
	if err != nil {
		t.Fatalf("read balances: %v", err)
	}
	defer rows.Close()
	out := map[wallet.AccountID]wallet.Satang{}
	for rows.Next() {
		var id wallet.AccountID
		var b wallet.Satang
		if err := rows.Scan(&id, &b); err != nil {
			t.Fatalf("scan balance: %v", err)
		}
		out[id] = b
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read balances: %v", err)
	}
	return out
}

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

	store := pgstore.New(pool)
	for range 2 {
		if err := store.Seed(ctx, wallet.SeedAccounts); err != nil {
			t.Fatalf("Seed: %v", err)
		}
	}
	got := balances(t, pool)
	if len(got) != len(wallet.SeedAccounts) {
		t.Errorf("%d accounts after seeding twice, want %d", len(got), len(wallet.SeedAccounts))
	}
	for _, a := range wallet.SeedAccounts {
		if b, ok := got[a.ID]; !ok || b != 0 {
			t.Errorf("%s: balance %d, present %v, want 0", a.ID, b, ok)
		}
	}

	svc := wallet.New(store, time.Now, newID)
	if _, err := svc.TopUp(ctx, wallet.TopUp{User: "stu-001", Key: "seed-topup", Amount: 2_500}); err != nil {
		t.Fatalf("TopUp: %v", err)
	}
	if err := store.Seed(ctx, wallet.SeedAccounts); err != nil {
		t.Fatalf("Seed after top up: %v", err)
	}
	if b := balances(t, pool)["stu-001"]; b != 2_500 {
		t.Errorf("stu-001 balance %d after seeding again, want 2500", b)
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
