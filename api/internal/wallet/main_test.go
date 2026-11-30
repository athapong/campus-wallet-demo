package wallet_test

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"campuswallet/api/internal/wallet"
)

const templateDB = "wallet_template"

var (
	adminPool *pgxpool.Pool
	container *postgres.PostgresContainer
	dbCounter atomic.Int64
)

func TestMain(m *testing.M) {
	code, err := run(m)
	if err != nil {
		fmt.Fprintln(os.Stderr, "wallet tests:", err)
		os.Exit(1)
	}
	os.Exit(code)
}

func run(m *testing.M) (int, error) {
	ctx := context.Background()
	var err error
	container, err = postgres.Run(ctx, "postgres:16-alpine",
		postgres.WithDatabase("wallet"),
		postgres.WithUsername("wallet"),
		postgres.WithPassword("test-only"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		return 0, fmt.Errorf("start postgres: %w", err)
	}
	defer func() {
		if err := container.Terminate(context.Background()); err != nil {
			fmt.Fprintln(os.Stderr, "terminate postgres:", err)
		}
	}()

	adminPool, err = pgxpool.New(ctx, dsn(ctx, "wallet"))
	if err != nil {
		return 0, err
	}
	defer adminPool.Close()

	if _, err := adminPool.Exec(ctx, "CREATE DATABASE "+templateDB); err != nil {
		return 0, fmt.Errorf("create template: %w", err)
	}
	tpl, err := pgxpool.New(ctx, dsn(ctx, templateDB))
	if err != nil {
		return 0, err
	}
	err = wallet.Migrate(ctx, tpl)
	tpl.Close()
	if err != nil {
		return 0, fmt.Errorf("migrate template: %w", err)
	}
	return m.Run(), nil
}

func dsn(ctx context.Context, db string) string {
	base, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		panic(err)
	}
	u, err := url.Parse(base)
	if err != nil {
		panic(err)
	}
	u.Path = "/" + db
	return u.String()
}

// newDB clones the migrated and seeded template into a fresh database and
// registers the ledger invariant check as a cleanup.
func newDB(tb testing.TB, maxConns int32) (*wallet.Service, *pgxpool.Pool) {
	tb.Helper()
	ctx := context.Background()
	name := fmt.Sprintf("t_%d", dbCounter.Add(1))
	if _, err := adminPool.Exec(ctx, "CREATE DATABASE "+name+" TEMPLATE "+templateDB); err != nil {
		tb.Fatalf("create %s: %v", name, err)
	}
	cfg, err := pgxpool.ParseConfig(dsn(ctx, name))
	if err != nil {
		tb.Fatal(err)
	}
	cfg.MaxConns = maxConns
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() {
		pool.Close()
		if _, err := adminPool.Exec(context.Background(), "DROP DATABASE "+name); err != nil {
			tb.Errorf("drop %s: %v", name, err)
		}
	})
	svc := wallet.NewService(pool)
	tb.Cleanup(func() { assertInvariants(tb, svc, pool) })
	return svc, pool
}

func assertInvariants(tb testing.TB, svc *wallet.Service, pool *pgxpool.Pool) {
	tb.Helper()
	ctx := context.Background()

	rows, err := pool.Query(ctx, `
		SELECT a.id, COALESCE(SUM(e.amount), 0)
		FROM accounts a LEFT JOIN ledger_entries e ON e.account_id = a.id
		WHERE a.kind <> 'system'
		GROUP BY a.id ORDER BY a.id`)
	if err != nil {
		tb.Fatalf("invariants: %v", err)
	}
	sums, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct {
		ID  string
		Sum int64
	}])
	if err != nil {
		tb.Fatalf("invariants: %v", err)
	}
	if len(sums) != 7 {
		tb.Errorf("invariant: %d non-system accounts, want 7", len(sums))
	}
	for _, s := range sums {
		w, err := svc.Wallet(ctx, wallet.AccountID(s.ID))
		if err != nil {
			tb.Errorf("invariant: Wallet(%s): %v", s.ID, err)
			continue
		}
		if w.Balance != s.Sum {
			tb.Errorf("invariant: Wallet(%s).Balance = %d, SQL SUM = %d", s.ID, w.Balance, s.Sum)
		}
		if s.Sum < 0 {
			tb.Errorf("invariant: %s balance %d < 0", s.ID, s.Sum)
		}
	}

	var unbalanced int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM (
			SELECT t.id FROM transactions t LEFT JOIN ledger_entries e ON e.transaction_id = t.id
			GROUP BY t.id HAVING count(e.id) <> 2 OR COALESCE(SUM(e.amount), 0) <> 0
		) bad`).Scan(&unbalanced); err != nil {
		tb.Fatalf("invariants: %v", err)
	}
	if unbalanced != 0 {
		tb.Errorf("invariant: %d transactions without exactly two entries summing to 0", unbalanced)
	}

	var total int64
	if err := pool.QueryRow(ctx, `SELECT COALESCE(SUM(amount), 0) FROM ledger_entries`).Scan(&total); err != nil {
		tb.Fatalf("invariants: %v", err)
	}
	if total != 0 {
		tb.Errorf("invariant: sum of all entries = %d, want 0", total)
	}
}

func topup(tb testing.TB, svc *wallet.Service, actor wallet.AccountID, amount int64) wallet.Result {
	tb.Helper()
	return mustExec(tb, svc, wallet.Command{
		Actor: actor, IdempotencyKey: fmt.Sprintf("topup-%s-%d", actor, dbCounter.Add(1)),
		Kind: wallet.KindTopup, Amount: amount,
	})
}

func mustExec(tb testing.TB, svc *wallet.Service, c wallet.Command) wallet.Result {
	tb.Helper()
	r, err := svc.Execute(context.Background(), c)
	if err != nil {
		tb.Fatalf("Execute(%+v): %v", c, err)
	}
	return r
}

func balance(tb testing.TB, svc *wallet.Service, id wallet.AccountID) int64 {
	tb.Helper()
	w, err := svc.Wallet(context.Background(), id)
	if err != nil {
		tb.Fatalf("Wallet(%s): %v", id, err)
	}
	return w.Balance
}

func count(tb testing.TB, pool *pgxpool.Pool, query string, args ...any) int {
	tb.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		tb.Fatalf("%s: %v", query, err)
	}
	return n
}

func wantCode(tb testing.TB, err error, want *wallet.Error) {
	tb.Helper()
	if !errors.Is(err, want) {
		tb.Fatalf("err = %v, want %s", err, want.Code)
	}
}
