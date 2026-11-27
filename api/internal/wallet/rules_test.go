package wallet_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"campuswallet/api/internal/wallet"
)

func payment(actor, payee wallet.AccountID, key string, amount int64) wallet.Command {
	return wallet.Command{Actor: actor, IdempotencyKey: key, Kind: wallet.KindPayment, Counterparty: payee, Amount: amount}
}

func transfer(actor, to wallet.AccountID, key string, amount int64) wallet.Command {
	return wallet.Command{Actor: actor, IdempotencyKey: key, Kind: wallet.KindTransfer, Counterparty: to, Amount: amount}
}

func topupCmd(actor wallet.AccountID, key string, amount int64) wallet.Command {
	return wallet.Command{Actor: actor, IdempotencyKey: key, Kind: wallet.KindTopup, Amount: amount}
}

// Rule 1: insufficient funds cancel the operation and write nothing.

func TestInsufficientFunds_WritesNothing(t *testing.T) {
	svc, pool := newDB(t, 4)
	ctx := context.Background()
	topup(t, svc, "stu-001", 10000)

	_, err := svc.Execute(ctx, transfer("stu-001", "stu-002", "k-over", 15000))
	wantCode(t, err, wallet.ErrInsufficientFunds)

	if got := count(t, pool, `SELECT count(*) FROM transactions`); got != 1 {
		t.Errorf("transactions = %d, want 1", got)
	}
	if got := count(t, pool, `SELECT count(*) FROM ledger_entries`); got != 2 {
		t.Errorf("ledger entries = %d, want 2", got)
	}
	if got := count(t, pool, `SELECT count(*) FROM transactions WHERE idempotency_key = 'k-over'`); got != 0 {
		t.Errorf("failed attempt stored its key %d times, want 0", got)
	}
	if got := balance(t, svc, "stu-001"); got != 10000 {
		t.Errorf("stu-001 = %d, want 10000", got)
	}
	if got := balance(t, svc, "stu-002"); got != 0 {
		t.Errorf("stu-002 = %d, want 0", got)
	}
}

func TestPayFromEmptyWallet(t *testing.T) {
	svc, pool := newDB(t, 4)
	_, err := svc.Execute(context.Background(), payment("stu-003", "bill-water", "k1", 1))
	wantCode(t, err, wallet.ErrInsufficientFunds)
	if got := count(t, pool, `SELECT count(*) FROM transactions`); got != 0 {
		t.Errorf("transactions = %d, want 0", got)
	}
	if got := count(t, pool, `SELECT count(*) FROM ledger_entries`); got != 0 {
		t.Errorf("ledger entries = %d, want 0", got)
	}
	if got := balance(t, svc, "bill-water"); got != 0 {
		t.Errorf("bill-water = %d, want 0", got)
	}
}

func TestExactBalanceSucceeds(t *testing.T) {
	svc, _ := newDB(t, 4)
	topup(t, svc, "stu-001", 4500)
	r := mustExec(t, svc, payment("stu-001", "mer-canteen", "k1", 4500))
	if r.Balance != 0 || r.Replayed {
		t.Errorf("result = %+v, want balance 0, not replayed", r)
	}
	if got := balance(t, svc, "stu-001"); got != 0 {
		t.Errorf("stu-001 = %d, want 0", got)
	}
	if got := balance(t, svc, "mer-canteen"); got != 4500 {
		t.Errorf("mer-canteen = %d, want 4500", got)
	}
}

// Rule 2: duplicate commands are prevented.

func TestReplaySamePayload(t *testing.T) {
	svc, pool := newDB(t, 4)
	first := mustExec(t, svc, topupCmd("stu-001", "k1", 50000))
	if first.Balance != 50000 || first.Replayed || first.TransactionID == "" {
		t.Fatalf("first = %+v", first)
	}
	mustExec(t, svc, topupCmd("stu-001", "k2", 10000))

	replay := mustExec(t, svc, topupCmd("stu-001", "k1", 50000))
	want := wallet.Result{TransactionID: first.TransactionID, Balance: 50000, Replayed: true}
	if replay != want {
		t.Errorf("replay = %+v, want %+v", replay, want)
	}
	if got := balance(t, svc, "stu-001"); got != 60000 {
		t.Errorf("stu-001 = %d, want 60000", got)
	}
	if got := count(t, pool, `SELECT count(*) FROM transactions`); got != 2 {
		t.Errorf("transactions = %d, want 2", got)
	}
}

func TestSameKeyDifferentPayload(t *testing.T) {
	svc, pool := newDB(t, 4)
	mustExec(t, svc, topupCmd("stu-001", "k1", 50000))
	_, err := svc.Execute(context.Background(), topupCmd("stu-001", "k1", 40000))
	wantCode(t, err, wallet.ErrIdempotencyConflict)
	if got := balance(t, svc, "stu-001"); got != 50000 {
		t.Errorf("stu-001 = %d, want 50000", got)
	}
	if got := count(t, pool, `SELECT count(*) FROM transactions`); got != 1 {
		t.Errorf("transactions = %d, want 1", got)
	}
}

func TestSameKeyDifferentEndpoint(t *testing.T) {
	svc, pool := newDB(t, 4)
	mustExec(t, svc, topupCmd("stu-001", "k1", 50000))
	_, err := svc.Execute(context.Background(), payment("stu-001", "mer-canteen", "k1", 50000))
	wantCode(t, err, wallet.ErrIdempotencyConflict)
	_, err = svc.Execute(context.Background(), transfer("stu-001", "stu-002", "k1", 50000))
	wantCode(t, err, wallet.ErrIdempotencyConflict)
	if got := balance(t, svc, "stu-001"); got != 50000 {
		t.Errorf("stu-001 = %d, want 50000", got)
	}
	if got := balance(t, svc, "mer-canteen"); got != 0 {
		t.Errorf("mer-canteen = %d, want 0", got)
	}
	if got := count(t, pool, `SELECT count(*) FROM transactions`); got != 1 {
		t.Errorf("transactions = %d, want 1", got)
	}
}

func TestKeysScopedPerUser(t *testing.T) {
	svc, _ := newDB(t, 4)
	a := mustExec(t, svc, topupCmd("stu-001", "shared-key", 50000))
	b := mustExec(t, svc, topupCmd("stu-002", "shared-key", 30000))
	if a.TransactionID == b.TransactionID || a.Replayed || b.Replayed {
		t.Errorf("a = %+v, b = %+v; want two distinct first executions", a, b)
	}
	if a.Balance != 50000 || b.Balance != 30000 {
		t.Errorf("balances = %d, %d; want 50000, 30000", a.Balance, b.Balance)
	}
	c := mustExec(t, svc, transfer("stu-001", "stu-003", "stu-002-key", 1000))
	d := mustExec(t, svc, payment("stu-002", "mer-canteen", "stu-002-key", 2000))
	if c.Replayed || d.Replayed || c.Balance != 49000 || d.Balance != 28000 {
		t.Errorf("c = %+v, d = %+v; want two first executions with balances 49000, 28000", c, d)
	}
}

func TestReplayAfterInsufficientFunds(t *testing.T) {
	svc, _ := newDB(t, 4)
	ctx := context.Background()
	_, err := svc.Execute(ctx, payment("stu-001", "mer-canteen", "k1", 4500))
	wantCode(t, err, wallet.ErrInsufficientFunds)

	mustExec(t, svc, topupCmd("stu-001", "k2", 10000))
	r := mustExec(t, svc, payment("stu-001", "mer-canteen", "k1", 4500))
	if r.Replayed || r.Balance != 5500 {
		t.Errorf("retry = %+v, want first execution with balance 5500", r)
	}
	if got := balance(t, svc, "mer-canteen"); got != 4500 {
		t.Errorf("mer-canteen = %d, want 4500", got)
	}
}

// Rule 4: balances are always correct.

func TestAtomicRollback(t *testing.T) {
	svc, pool := newDB(t, 4)
	ctx := context.Background()
	topup(t, svc, "stu-001", 10000)

	boom := errors.New("injected fault after append")
	wallet.SetFaultAfterAppend(svc, func() error { return boom })
	_, err := svc.Execute(ctx, payment("stu-001", "mer-canteen", "k1", 4500))
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the injected fault", err)
	}
	if got := count(t, pool, `SELECT count(*) FROM transactions`); got != 1 {
		t.Errorf("transactions = %d, want 1", got)
	}
	if got := count(t, pool, `SELECT count(*) FROM ledger_entries`); got != 2 {
		t.Errorf("ledger entries = %d, want 2", got)
	}
	if got := balance(t, svc, "mer-canteen"); got != 0 {
		t.Errorf("mer-canteen = %d, want 0", got)
	}

	wallet.SetFaultAfterAppend(svc, nil)
	r := mustExec(t, svc, payment("stu-001", "mer-canteen", "k1", 4500))
	if r.Replayed || r.Balance != 5500 {
		t.Errorf("retry = %+v, want first execution with balance 5500 (key not burned)", r)
	}
}

func TestLedgerAppendOnly(t *testing.T) {
	svc, pool := newDB(t, 4)
	ctx := context.Background()
	topup(t, svc, "stu-001", 10000)

	for _, stmt := range []string{
		`UPDATE ledger_entries SET amount = amount * 2`,
		`DELETE FROM ledger_entries`,
		`TRUNCATE ledger_entries`,
		`UPDATE transactions SET amount = 1`,
		`DELETE FROM transactions`,
		`TRUNCATE transactions CASCADE`,
	} {
		_, err := pool.Exec(ctx, stmt)
		if err == nil || !strings.Contains(err.Error(), "append-only") {
			t.Errorf("%s: err = %v, want an append-only error", stmt, err)
		}
	}
	if got := count(t, pool, `SELECT count(*) FROM ledger_entries`); got != 2 {
		t.Errorf("ledger entries = %d, want 2", got)
	}
	if got := balance(t, svc, "stu-001"); got != 10000 {
		t.Errorf("stu-001 = %d, want 10000", got)
	}
}

func TestUnbalancedPostingRejected(t *testing.T) {
	_, pool := newDB(t, 4)
	ctx := context.Background()

	for name, entries := range map[string]string{
		"one entry":         `('stu-001', 100)`,
		"two entries off":   `('stu-001', 100), ('sys-topup', -99)`,
		"three entries sum": `('stu-001', 100), ('stu-002', 100), ('sys-topup', -200)`,
	} {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(ctx, `
			WITH t AS (
				INSERT INTO transactions (kind, actor_id, amount, idempotency_key, request_hash, reply_balance)
				VALUES ('topup', 'stu-001', 100, 'raw', decode(repeat('00', 32), 'hex'), 100) RETURNING id)
			INSERT INTO ledger_entries (transaction_id, account_id, amount)
			SELECT t.id, v.account_id, v.amount FROM t, (VALUES `+entries+`) AS v(account_id, amount)`)
		if err != nil {
			t.Fatalf("%s: insert: %v", name, err)
		}
		err = tx.Commit(ctx)
		if sqlState(err) != "23514" {
			t.Errorf("%s: commit err = %v, want SQLSTATE 23514", name, err)
		}
	}
	if got := count(t, pool, `SELECT count(*) FROM ledger_entries`); got != 0 {
		t.Errorf("ledger entries = %d, want 0", got)
	}
}

func TestNegativeBalanceRejectedByNet(t *testing.T) {
	_, pool := newDB(t, 4)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx, `
		WITH t AS (
			INSERT INTO transactions (kind, actor_id, amount, idempotency_key, request_hash, reply_balance)
			VALUES ('transfer', 'stu-001', 100, 'raw', decode(repeat('00', 32), 'hex'), -100) RETURNING id)
		INSERT INTO ledger_entries (transaction_id, account_id, amount)
		SELECT t.id, v.account_id, v.amount FROM t, (VALUES ('stu-001', -100), ('stu-002', 100)) AS v(account_id, amount)`)
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	err = tx.Commit(ctx)
	if sqlState(err) != "23514" {
		t.Errorf("commit err = %v, want SQLSTATE 23514", err)
	}
	if got := count(t, pool, `SELECT count(*) FROM transactions`); got != 0 {
		t.Errorf("transactions = %d, want 0", got)
	}

	// The system source is allowed to go negative.
	tx, err = pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx, `
		WITH t AS (
			INSERT INTO transactions (kind, actor_id, amount, idempotency_key, request_hash, reply_balance)
			VALUES ('topup', 'stu-001', 100, 'raw', decode(repeat('00', 32), 'hex'), 100) RETURNING id)
		INSERT INTO ledger_entries (transaction_id, account_id, amount)
		SELECT t.id, v.account_id, v.amount FROM t, (VALUES ('sys-topup', -100), ('stu-001', 100)) AS v(account_id, amount)`)
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Errorf("system debit commit: %v", err)
	}
}

func TestTransactionWithoutEntriesRejected(t *testing.T) {
	_, pool := newDB(t, 4)
	_, err := pool.Exec(context.Background(), `
		INSERT INTO transactions (kind, actor_id, amount, idempotency_key, request_hash, reply_balance)
		VALUES ('topup', 'stu-001', 100, 'raw', decode(repeat('00', 32), 'hex'), 100)`)
	if sqlState(err) != "23514" {
		t.Errorf("err = %v, want SQLSTATE 23514", err)
	}
	if got := count(t, pool, `SELECT count(*) FROM transactions`); got != 0 {
		t.Errorf("transactions = %d, want 0", got)
	}
}

// TestFloorNetSerializesRawDebits pins that the commit-time floor check locks
// the debited account, so two raw-SQL debits cannot both pass it unseen.
func TestFloorNetSerializesRawDebits(t *testing.T) {
	svc, pool := newDB(t, 4)
	ctx := context.Background()
	topup(t, svc, "stu-001", 100)

	debit := func(key string) pgx.Tx {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
		_, err = tx.Exec(ctx, `
			WITH t AS (
				INSERT INTO transactions (kind, actor_id, amount, idempotency_key, request_hash, reply_balance)
				VALUES ('payment', 'stu-001', 100, $1, decode(repeat('00', 32), 'hex'), 0) RETURNING id)
			INSERT INTO ledger_entries (transaction_id, account_id, amount)
			SELECT t.id, v.account_id, v.amount FROM t, (VALUES ('stu-001', -100), ('mer-canteen', 100)) AS v(account_id, amount)`, key)
		if err != nil {
			t.Fatalf("insert %s: %v", key, err)
		}
		return tx
	}
	first, second := debit("raw-1"), debit("raw-2")
	if _, err := first.Exec(ctx, `SET CONSTRAINTS ALL IMMEDIATE`); err != nil {
		t.Fatalf("first check: %v", err)
	}
	secondCheck := make(chan error, 1)
	go func() {
		_, err := second.Exec(ctx, `SET CONSTRAINTS ALL IMMEDIATE`)
		secondCheck <- err
	}()
	var secondErr error
	finished := false
	for deadline := time.Now().Add(5 * time.Second); !finished; {
		select {
		case secondErr = <-secondCheck:
			finished = true
			continue
		case <-time.After(10 * time.Millisecond):
		}
		if count(t, pool, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("second check neither finished nor waited on a lock")
		}
	}
	if finished {
		t.Fatalf("second check finished while the first debit was uncommitted (err = %v); want it to wait for the lock", secondErr)
	}
	if err := first.Commit(ctx); err != nil {
		t.Fatalf("first commit: %v", err)
	}
	if err := <-secondCheck; sqlState(err) != "23514" {
		t.Errorf("second check err = %v, want SQLSTATE 23514", err)
	}
	if got := balance(t, svc, "stu-001"); got != 0 {
		t.Errorf("stu-001 = %d, want 0", got)
	}
}

func TestBalanceEqualsSum(t *testing.T) {
	svc, pool := newDB(t, 4)
	mustExec(t, svc, topupCmd("stu-001", "k1", 50000))
	mustExec(t, svc, topupCmd("stu-002", "k1", 20000))
	mustExec(t, svc, transfer("stu-001", "stu-002", "k2", 15000))
	mustExec(t, svc, payment("stu-002", "mer-canteen", "k2", 4500))
	mustExec(t, svc, payment("stu-001", "bill-electric", "k3", 12000))
	mustExec(t, svc, payment("mer-canteen", "mer-bookstore", "k1", 500))

	want := map[wallet.AccountID]int64{
		"stu-001": 23000, "stu-002": 30500, "stu-003": 0,
		"mer-canteen": 4000, "mer-bookstore": 500, "bill-water": 0, "bill-electric": 12000,
	}
	for id, w := range want {
		var sum int64
		if err := pool.QueryRow(context.Background(),
			`SELECT COALESCE(SUM(amount), 0) FROM ledger_entries WHERE account_id = $1`, id).Scan(&sum); err != nil {
			t.Fatal(err)
		}
		if got := balance(t, svc, id); got != w || sum != w {
			t.Errorf("%s: Wallet = %d, SUM = %d, want %d", id, got, sum, w)
		}
	}
	var sys int64
	if err := pool.QueryRow(context.Background(),
		`SELECT SUM(amount) FROM ledger_entries WHERE account_id = 'sys-topup'`).Scan(&sys); err != nil {
		t.Fatal(err)
	}
	if sys != -70000 {
		t.Errorf("sys-topup = %d, want -70000", sys)
	}
}

func sqlState(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}
