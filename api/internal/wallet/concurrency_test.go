package wallet_test

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"sync"
	"testing"

	"campuswallet/api/internal/wallet"
)

type outcome struct {
	res wallet.Result
	err error
}

// race runs every command at once behind a start barrier and returns the
// outcomes in input order.
func race(svc *wallet.Service, cmds []wallet.Command) []outcome {
	out := make([]outcome, len(cmds))
	var ready, done sync.WaitGroup
	start := make(chan struct{})
	for i, c := range cmds {
		ready.Add(1)
		done.Add(1)
		go func() {
			defer done.Done()
			ready.Done()
			<-start
			r, err := svc.Execute(context.Background(), c)
			out[i] = outcome{r, err}
		}()
	}
	ready.Wait()
	close(start)
	done.Wait()
	return out
}

// Rule 3: concurrent transactions are safe.

func TestConcurrentDebitsNeverOverdraw(t *testing.T) {
	svc, pool := newDB(t, 50)
	topup(t, svc, "stu-001", 100000)

	cmds := make([]wallet.Command, 50)
	for i := range cmds {
		cmds[i] = payment("stu-001", "mer-canteen", fmt.Sprintf("debit-%d", i), 3000)
	}
	var ok, insufficient int
	for _, o := range race(svc, cmds) {
		switch {
		case o.err == nil:
			ok++
		case errors.Is(o.err, wallet.ErrInsufficientFunds):
			insufficient++
		default:
			t.Errorf("unexpected error: %v", o.err)
		}
	}
	if ok != 33 || insufficient != 17 {
		t.Errorf("succeeded = %d, insufficient = %d; want 33, 17", ok, insufficient)
	}
	if got := balance(t, svc, "stu-001"); got != 1000 {
		t.Errorf("stu-001 = %d, want 1000", got)
	}
	if got := balance(t, svc, "mer-canteen"); got != 99000 {
		t.Errorf("mer-canteen = %d, want 99000", got)
	}
	if got := count(t, pool, `SELECT count(*) FROM transactions WHERE kind = 'payment'`); got != 33 {
		t.Errorf("payment transactions = %d, want 33", got)
	}
}

func TestOppositeTransfersNoDeadlock(t *testing.T) {
	svc, _ := newDB(t, 20)
	topup(t, svc, "stu-001", 1_000_000)
	topup(t, svc, "stu-002", 1_000_000)

	for round := range 20 {
		var cmds []wallet.Command
		for i := range 5 {
			cmds = append(cmds,
				transfer("stu-001", "stu-002", fmt.Sprintf("a-%d-%d", round, i), 100),
				transfer("stu-002", "stu-001", fmt.Sprintf("b-%d-%d", round, i), 100))
		}
		for _, o := range race(svc, cmds) {
			if o.err != nil {
				t.Fatalf("round %d: %v", round, o.err)
			}
		}
	}
	if a, b := balance(t, svc, "stu-001"), balance(t, svc, "stu-002"); a != 1_000_000 || b != 1_000_000 {
		t.Errorf("balances = %d, %d; want 1000000, 1000000", a, b)
	}
}

func TestConcurrentCreditsToMerchant(t *testing.T) {
	svc, _ := newDB(t, 30)
	students := []wallet.AccountID{"stu-001", "stu-002", "stu-003"}
	for _, s := range students {
		topup(t, svc, s, 10000)
	}
	var cmds []wallet.Command
	for _, s := range students {
		for i := range 20 {
			cmds = append(cmds, payment(s, "mer-canteen", fmt.Sprintf("pay-%d", i), 100))
		}
	}
	for _, o := range race(svc, cmds) {
		if o.err != nil {
			t.Errorf("payment: %v", o.err)
		}
	}
	if got := balance(t, svc, "mer-canteen"); got != 6000 {
		t.Errorf("mer-canteen = %d, want 6000", got)
	}
	for _, s := range students {
		if got := balance(t, svc, s); got != 8000 {
			t.Errorf("%s = %d, want 8000", s, got)
		}
	}
}

func TestSameKeyConcurrent(t *testing.T) {
	svc, pool := newDB(t, 20)
	topup(t, svc, "stu-001", 100000)

	cmds := make([]wallet.Command, 20)
	for i := range cmds {
		cmds[i] = payment("stu-001", "mer-canteen", "same-key", 1000)
	}
	var first int
	var txID string
	for _, o := range race(svc, cmds) {
		if o.err != nil {
			t.Fatalf("Execute: %v", o.err)
		}
		if !o.res.Replayed {
			first++
		}
		if txID == "" {
			txID = o.res.TransactionID
		}
		if o.res.TransactionID != txID || o.res.Balance != 99000 {
			t.Errorf("result = %+v, want transaction %s with balance 99000", o.res, txID)
		}
	}
	if first != 1 {
		t.Errorf("first executions = %d, want 1", first)
	}
	if got := count(t, pool, `SELECT count(*) FROM transactions WHERE idempotency_key = 'same-key'`); got != 1 {
		t.Errorf("transactions with the key = %d, want 1", got)
	}
	if got := balance(t, svc, "stu-001"); got != 99000 {
		t.Errorf("stu-001 = %d, want 99000", got)
	}
	if got := balance(t, svc, "mer-canteen"); got != 1000 {
		t.Errorf("mer-canteen = %d, want 1000", got)
	}
}

func TestSameKeyConcurrentDifferentPayload(t *testing.T) {
	svc, pool := newDB(t, 20)
	topup(t, svc, "stu-001", 100000)

	cmds := make([]wallet.Command, 20)
	for i := range cmds {
		cmds[i] = payment("stu-001", "mer-canteen", "same-key", int64(i+1)*100)
	}
	var winners []int64
	conflicts := 0
	for i, o := range race(svc, cmds) {
		switch {
		case o.err == nil:
			winners = append(winners, cmds[i].Amount)
		case errors.Is(o.err, wallet.ErrIdempotencyConflict):
			conflicts++
		default:
			t.Errorf("unexpected error: %v", o.err)
		}
	}
	if len(winners) != 1 || conflicts != 19 {
		t.Fatalf("winners = %v, conflicts = %d; want 1 winner, 19 conflicts", winners, conflicts)
	}
	if got := balance(t, svc, "stu-001"); got != 100000-winners[0] {
		t.Errorf("stu-001 = %d, want %d", got, 100000-winners[0])
	}
	if got := count(t, pool, `SELECT count(*) FROM transactions WHERE idempotency_key = 'same-key'`); got != 1 {
		t.Errorf("transactions with the key = %d, want 1", got)
	}
}

func TestConcurrent_MixedLoad(t *testing.T) {
	svc, pool := newDB(t, 16)
	ctx := context.Background()
	accounts := []wallet.AccountID{"stu-001", "stu-002", "stu-003", "mer-canteen", "mer-bookstore", "bill-water", "bill-electric"}
	users := accounts[:3]
	payees := accounts[3:]

	rng := rand.New(rand.NewPCG(2026, 11)) //nolint:gosec // seeded so a failing load replays exactly
	var cmds []wallet.Command
	for i := range 400 {
		if len(cmds) > 0 && rng.IntN(10) == 0 {
			cmds = append(cmds, cmds[rng.IntN(len(cmds))])
			continue
		}
		actor := accounts[rng.IntN(len(accounts))]
		key := fmt.Sprintf("mix-%d", i)
		amount := int64(rng.IntN(5000) + 1)
		switch rng.IntN(3) {
		case 0:
			cmds = append(cmds, topupCmd(actor, key, amount))
		case 1:
			cmds = append(cmds, transfer(actor, users[rng.IntN(len(users))], key, amount))
		default:
			cmds = append(cmds, payment(actor, payees[rng.IntN(len(payees))], key, amount))
		}
	}

	out := make([]outcome, len(cmds))
	var wg sync.WaitGroup
	for w := range 8 {
		wg.Go(func() {
			for i := w; i < len(cmds); i += 8 {
				r, err := svc.Execute(ctx, cmds[i])
				out[i] = outcome{r, err}
			}
		})
	}
	wg.Wait()

	txByKey := map[string]string{}
	distinct := map[string]bool{}
	var toppedUp int64
	replays := 0
	for i, o := range out {
		c := cmds[i]
		if o.err != nil {
			if !errors.Is(o.err, wallet.ErrInsufficientFunds) && !errors.Is(o.err, wallet.ErrSelfTransfer) {
				t.Errorf("Execute(%+v): unexpected error %v", c, o.err)
			}
			continue
		}
		k := string(c.Actor) + "|" + c.IdempotencyKey
		if prev, seen := txByKey[k]; seen && prev != o.res.TransactionID {
			t.Errorf("key %s produced two transactions: %s and %s", k, prev, o.res.TransactionID)
		}
		txByKey[k] = o.res.TransactionID
		if o.res.Replayed {
			replays++
		}
		if !distinct[o.res.TransactionID] && c.Kind == wallet.KindTopup {
			toppedUp += c.Amount
		}
		distinct[o.res.TransactionID] = true
	}
	if got := count(t, pool, `SELECT count(*) FROM transactions`); got != len(distinct) {
		t.Errorf("transactions = %d, distinct successful results = %d", got, len(distinct))
	}
	if replays == 0 {
		t.Error("no command was replayed; the reused keys never reached the replay path")
	}
	var held int64
	for _, a := range accounts {
		held += balance(t, svc, a)
	}
	if held != toppedUp {
		t.Errorf("money held by accounts = %d, money topped up = %d", held, toppedUp)
	}
	t.Logf("%d commands, %d transactions, %d replays, %d satang topped up", len(cmds), len(distinct), replays, toppedUp)
}
