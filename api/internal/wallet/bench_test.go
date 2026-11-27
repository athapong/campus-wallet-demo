package wallet_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"
)

// BenchmarkExecutePaymentLargeWallet measures Execute for a payment from a
// wallet that already holds 10,000 ledger entries, and reports p50 and p95.
func BenchmarkExecutePaymentLargeWallet(b *testing.B) {
	svc, pool := newDB(b, 4)
	ctx := context.Background()
	_, err := pool.Exec(ctx, `
		WITH t AS (
			INSERT INTO transactions (kind, actor_id, amount, idempotency_key, request_hash, reply_balance)
			SELECT 'topup', 'stu-001', 1000, 'seed-' || g, decode(repeat('00', 32), 'hex'), 1000 * g
			FROM generate_series(1, 10000) g
			RETURNING id, amount)
		INSERT INTO ledger_entries (transaction_id, account_id, amount)
		SELECT id, 'stu-001', amount FROM t
		UNION ALL
		SELECT id, 'sys-topup', -amount FROM t`)
	if err != nil {
		b.Fatalf("seed: %v", err)
	}
	if got := count(b, pool, `SELECT count(*) FROM ledger_entries WHERE account_id = 'stu-001'`); got != 10000 {
		b.Fatalf("stu-001 entries = %d, want 10000", got)
	}
	if _, err := pool.Exec(ctx, `ANALYZE`); err != nil {
		b.Fatal(err)
	}

	var samples []time.Duration
	i := 0
	for b.Loop() {
		i++
		start := time.Now()
		_, err := svc.Execute(ctx, payment("stu-001", "mer-canteen", fmt.Sprintf("bench-%d", i), 1))
		samples = append(samples, time.Since(start))
		if err != nil {
			b.Fatal(err)
		}
	}
	slices.Sort(samples)
	pct := func(p float64) float64 {
		return float64(samples[int(p*float64(len(samples)-1))].Microseconds()) / 1000
	}
	b.ReportMetric(pct(0.50), "p50-ms")
	b.ReportMetric(pct(0.95), "p95-ms")
}
