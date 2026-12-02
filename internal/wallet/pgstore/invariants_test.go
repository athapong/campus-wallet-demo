package pgstore_test

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/athapong/campus-wallet-demo/internal/wallet/pgstore/pgtest"
	"github.com/athapong/campus-wallet-demo/internal/wallet/storetest"
)

// balanceDrift lists accounts whose balance differs from the sum of their entries.
const balanceDrift = `
	SELECT a.id FROM accounts a
	LEFT JOIN (SELECT account_id, sum(amount) AS total FROM ledger_entries GROUP BY account_id) e ON e.account_id = a.id
	WHERE a.balance <> coalesce(e.total, 0)
	ORDER BY a.id`

// unbalancedMovements lists transfers and payments without exactly two legs summing to 0.
const unbalancedMovements = `
	SELECT transaction_id::text FROM ledger_entries
	WHERE type <> 'topup'
	GROUP BY transaction_id
	HAVING count(*) <> 2 OR sum(amount) <> 0
	ORDER BY 1`

func ids(t *testing.T, pool *pgxpool.Pool, query string) []string {
	t.Helper()
	rows, _ := pool.Query(context.Background(), query)
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	return out
}

func TestPG_LedgerInvariantQueries(t *testing.T) {
	ctx := context.Background()
	pool := pgtest.DB(t)
	storetest.RunRule(t, "RandomOperations_LedgerBalanced", func(*testing.T) storetest.Harness { return harness(pool) })

	var entries, movements int
	if err := pool.QueryRow(ctx, "SELECT count(*), count(DISTINCT transaction_id) FILTER (WHERE type <> 'topup') FROM ledger_entries").
		Scan(&entries, &movements); err != nil {
		t.Fatalf("count entries: %v", err)
	}
	if entries == 0 || movements == 0 {
		t.Fatalf("%d entries and %d transfers or payments after the random operations, want some of each", entries, movements)
	}
	t.Logf("checked %d entries and %d transfers or payments", entries, movements)
	if got := ids(t, pool, balanceDrift); len(got) != 0 {
		t.Errorf("accounts whose balance differs from their entries: %v", got)
	}
	if got := ids(t, pool, unbalancedMovements); len(got) != 0 {
		t.Errorf("transfers or payments without two legs summing to 0: %v", got)
	}

	// Negative control: each query finds a break made behind the adapter's back.
	if _, err := pool.Exec(ctx, "UPDATE accounts SET balance = balance + 1 WHERE id = 'stu-002'"); err != nil {
		t.Fatalf("corrupt a balance: %v", err)
	}
	if got := ids(t, pool, balanceDrift); !slices.Equal(got, []string{"stu-002"}) {
		t.Errorf("after corrupting stu-002, balance query returned %v, want [stu-002]", got)
	}
	const lone = "00000000-0000-7000-8000-000000000001"
	if _, err := pool.Exec(ctx, `INSERT INTO ledger_entries (transaction_id, account_id, type, amount, counterparty_id, created_at)
		VALUES ($1, 'mer-canteen', 'payment', 5, 'stu-003', now())`, lone); err != nil {
		t.Fatalf("insert a lone leg: %v", err)
	}
	if got := ids(t, pool, unbalancedMovements); !slices.Equal(got, []string{lone}) {
		t.Errorf("after inserting a lone leg, movement query returned %v, want [%s]", got, lone)
	}
}
