package pgstore_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/athapong/campus-wallet-demo/internal/wallet"
	"github.com/athapong/campus-wallet-demo/internal/wallet/pgstore/pgtest"
	"github.com/athapong/campus-wallet-demo/internal/wallet/storetest"
)

const (
	stuA    wallet.AccountID = "stu-001"
	stuB    wallet.AccountID = "stu-002"
	stuC    wallet.AccountID = "stu-003"
	canteen wallet.AccountID = "mer-canteen"
)

type pgEnv struct {
	pool *pgxpool.Pool
	h    storetest.Harness
	svc  *wallet.Service
}

// newPGEnv seeds a fresh database and checks the ledger when the test ends.
func newPGEnv(t *testing.T) pgEnv {
	t.Helper()
	pool := pgtest.DB(t)
	h := harness(pool)
	if err := h.Store.Seed(context.Background(), wallet.SeedAccounts); err != nil {
		t.Fatalf("seed: %v", err)
	}
	t.Cleanup(func() { storetest.CheckLedger(t, h) })
	return pgEnv{pool: pool, h: h, svc: wallet.New(h.Store, time.Now, newID)}
}

func (e pgEnv) topUp(t *testing.T, user wallet.AccountID, amount wallet.Satang) {
	t.Helper()
	key := wallet.IdempotencyKey("topup-" + newID())
	if _, err := e.svc.TopUp(context.Background(), wallet.TopUp{User: user, Key: key, Amount: amount}); err != nil {
		t.Fatalf("top up %s: %v", user, err)
	}
}

type outcome struct {
	r   wallet.Receipt
	err error
}

// gate holds every transaction after BEGIN until need of them are open, so
// they all reach their row locks together. Later transactions pass straight
// through.
type gate struct {
	wallet.Store
	need    int64
	arrived atomic.Int64
	open    chan struct{}
	opened  time.Time
}

func (g *gate) InTx(ctx context.Context, fn func(wallet.Tx) error) error {
	return g.Store.InTx(ctx, func(tx wallet.Tx) error {
		if g.arrived.Add(1) == g.need {
			g.opened = time.Now()
			close(g.open)
		}
		<-g.open
		return fn(tx)
	})
}

// race runs n calls of fn at once, each on a service whose transactions wait
// at a gate until as many as the pool can hold are open. It returns the
// outcomes in index order and the time from the gate opening to the last return.
func (e pgEnv) race(n int, fn func(svc *wallet.Service, i int) (wallet.Receipt, error)) ([]outcome, time.Duration) {
	g := &gate{Store: e.h.Store, need: int64(min(n, int(e.pool.Config().MaxConns))), open: make(chan struct{})}
	svc := wallet.New(g, time.Now, newID)
	out := make([]outcome, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { out[i].r, out[i].err = fn(svc, i) })
	}
	wg.Wait()
	return out, time.Since(g.opened)
}

func isDeadlock(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "40P01"
}

func TestPG_ConcurrentDebits_NeverNegative(t *testing.T) {
	e := newPGEnv(t)
	ctx := context.Background()
	e.topUp(t, stuA, 10_000)

	out, elapsed := e.race(50, func(svc *wallet.Service, i int) (wallet.Receipt, error) {
		key := wallet.IdempotencyKey(fmt.Sprintf("debit-%02d", i))
		return svc.Pay(ctx, wallet.Pay{User: stuA, Key: key, Payee: canteen, Amount: 700})
	})

	var applied []wallet.Satang
	insufficient := 0
	for i, o := range out {
		switch {
		case o.err == nil:
			applied = append(applied, o.r.Balance)
		case errors.Is(o.err, wallet.ErrInsufficientFunds):
			insufficient++
		default:
			t.Errorf("debit %d: unexpected error %v", i, o.err)
		}
	}
	if len(applied) != 14 || insufficient != 36 {
		t.Errorf("%d applied and %d insufficient_funds, want 14 and 36", len(applied), insufficient)
	}
	slices.Sort(applied)
	for k, b := range applied {
		if want := 10_000 - 700*wallet.Satang(len(applied)-k); b != want {
			t.Errorf("applied debits returned balances %v, want one each of 9300 down to 200", applied)
			break
		}
	}
	got := balances(t, e.pool)
	if got[stuA] != 200 || got[canteen] != 9_800 {
		t.Errorf("final balances stu-001 %d and mer-canteen %d, want 200 and 9800", got[stuA], got[canteen])
	}
	t.Logf("50 concurrent debits took %v on %d open connections", elapsed, e.pool.Stat().TotalConns())
	if elapsed > 5*time.Second {
		t.Errorf("50 concurrent debits took %v, over the 5 s limit", elapsed)
	}
}

func TestPG_OppositeTransfers_NoDeadlock(t *testing.T) {
	e := newPGEnv(t)
	ctx := context.Background()
	e.topUp(t, stuB, 10_000)
	e.topUp(t, stuC, 10_000)

	out, _ := e.race(100, func(svc *wallet.Service, i int) (wallet.Receipt, error) {
		from, to := stuB, stuC
		if i%2 == 1 {
			from, to = stuC, stuB
		}
		key := wallet.IdempotencyKey(fmt.Sprintf("opposite-%03d", i))
		return svc.Transfer(ctx, wallet.Transfer{User: from, Key: key, To: to, Amount: 100})
	})

	var failed []error
	deadlocks := 0
	for _, o := range out {
		if o.err != nil {
			failed = append(failed, o.err)
			if isDeadlock(o.err) {
				deadlocks++
			}
		}
	}
	if len(failed) != 0 {
		t.Errorf("%d of 100 transfers failed, %d with deadlock_detected (40P01), want 0; first: %v", len(failed), deadlocks, failed[0])
	}
	if got := balances(t, e.pool); got[stuB] != 10_000 || got[stuC] != 10_000 {
		t.Errorf("balances stu-002 %d and stu-003 %d after 50 transfers each way, want 10000 each", got[stuB], got[stuC])
	}
}

func TestPG_SameKeyConcurrent_MovesOnce(t *testing.T) {
	e := newPGEnv(t)
	ctx := context.Background()
	e.topUp(t, stuA, 10_000)
	before, err := e.h.Snapshot(ctx)
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}

	cmd := wallet.Transfer{User: stuA, Key: "same-key", To: stuB, Amount: 5_000}
	out, _ := e.race(20, func(svc *wallet.Service, _ int) (wallet.Receipt, error) { return svc.Transfer(ctx, cmd) })

	fresh := 0
	for i, o := range out {
		if o.err != nil {
			t.Errorf("request %d: %v", i, o.err)
			continue
		}
		if !o.r.Replayed {
			fresh++
		}
		if o.r.TransactionID != out[0].r.TransactionID || o.r.Balance != out[0].r.Balance {
			t.Errorf("request %d returned (%s, %d), request 0 returned (%s, %d)",
				i, o.r.TransactionID, o.r.Balance, out[0].r.TransactionID, out[0].r.Balance)
		}
	}
	if fresh != 1 {
		t.Errorf("%d requests moved money, want 1 and 19 replays", fresh)
	}
	after, err := e.h.Snapshot(ctx)
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if d := len(after.Entries) - len(before.Entries); d != 2 {
		t.Errorf("%d new ledger entries, want 2", d)
	}
	if d := after.Records - before.Records; d != 1 {
		t.Errorf("%d new idempotency records, want 1", d)
	}
	if got := balances(t, e.pool); got[stuA] != 5_000 || got[stuB] != 5_000 || out[0].r.Balance != 5_000 {
		t.Errorf("stu-001 %d, stu-002 %d, receipt balance %d, want 5000 each", got[stuA], got[stuB], out[0].r.Balance)
	}
}
