// Package storetest is the shared rule suite for every adapter of the wallet
// store port, plus the helpers the suite uses: CheckLedger, the FailCredit
// decorator and a recording store.
package storetest

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/athapong/campus-wallet-demo/internal/wallet"
)

// State is the backing state of an adapter, read directly and not through the port.
type State struct {
	Accounts []wallet.Account
	Entries  []wallet.Entry
	Records  int
}

// Harness is one fresh, empty adapter and a way to read its raw state.
type Harness struct {
	Store    wallet.Store
	Snapshot func(context.Context) (State, error)
}

// ErrForcedCredit is the error FailCredit returns from the credit leg.
var ErrForcedCredit = errors.New("storetest: forced credit failure")

// FailCredit wraps a Store and fails the second Post of every transaction,
// the credit leg, after the debit is already written in the transaction.
type FailCredit struct{ wallet.Store }

func (f FailCredit) InTx(ctx context.Context, fn func(wallet.Tx) error) error {
	return f.Store.InTx(ctx, func(tx wallet.Tx) error { return fn(&failCreditTx{Tx: tx}) })
}

type failCreditTx struct {
	wallet.Tx
	posts int
}

func (t *failCreditTx) Post(ctx context.Context, e wallet.Entry) (wallet.Satang, error) {
	t.posts++
	if t.posts == 2 {
		return 0, ErrForcedCredit
	}
	return t.Tx.Post(ctx, e)
}

// CheckLedger reads a snapshot of h and checks it with CheckState.
func CheckLedger(t testing.TB, h Harness) {
	t.Helper()
	s, err := h.Snapshot(context.Background())
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	CheckState(t, s)
}

// CheckState fails t unless every balance equals the sum of its entries and
// is not negative, every entry has the sign and counterparty its type
// requires, a top up has one leg, and every other transaction has exactly
// two legs that sum to 0.
func CheckState(t testing.TB, s State) {
	t.Helper()
	sums := map[wallet.AccountID]wallet.Satang{}
	legs := map[string][]wallet.Entry{}
	for _, e := range s.Entries {
		if !entryShapeOK(e) {
			t.Errorf("ledger: entry %+v breaks the sign or counterparty rule of its type", e)
		}
		sums[e.Account] += e.Amount
		legs[e.TransactionID] = append(legs[e.TransactionID], e)
	}
	for _, a := range s.Accounts {
		if a.Balance != sums[a.ID] {
			t.Errorf("ledger: %s balance %d, entries sum to %d", a.ID, a.Balance, sums[a.ID])
		}
		if a.Balance < 0 {
			t.Errorf("ledger: %s balance %d is negative", a.ID, a.Balance)
		}
	}
	for id, es := range legs {
		if es[0].Type == wallet.EntryTopUp {
			if len(es) != 1 {
				t.Errorf("ledger: top up %s has %d legs", id, len(es))
			}
			continue
		}
		var sum wallet.Satang
		for _, e := range es {
			sum += e.Amount
		}
		if len(es) != 2 || sum != 0 {
			t.Errorf("ledger: transaction %s has %d legs summing to %d", id, len(es), sum)
		}
	}
}

// entryShapeOK mirrors the CHECK constraints on ledger_entries in docs/design.md section 2.
func entryShapeOK(e wallet.Entry) bool {
	switch e.Type {
	case wallet.EntryTopUp:
		return e.Amount > 0 && e.Counterparty == ""
	case wallet.EntryTransferIn:
		return e.Amount > 0 && e.Counterparty != ""
	case wallet.EntryTransferOut:
		return e.Amount < 0 && e.Counterparty != ""
	case wallet.EntryPayment:
		return e.Amount != 0 && e.Counterparty != ""
	}
	return false
}

// Run runs every rule test, each on a fresh harness seeded with wallet.SeedAccounts.
func Run(t *testing.T, newHarness func(t *testing.T) Harness) {
	for _, r := range rules {
		t.Run(r.name, func(t *testing.T) {
			r.fn(t, setup(t, newHarness(t)))
		})
	}
}

// clock advances one millisecond every `every` calls, so every > 1 gives
// equal timestamps to consecutive movements.
type clock struct {
	mu    sync.Mutex
	now   time.Time
	calls int
	every int
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	if c.calls%c.every == 0 {
		c.now = c.now.Add(time.Millisecond)
	}
	return c.now
}

type env struct {
	t       *testing.T
	h       Harness
	clock   *clock
	svc     *wallet.Service
	failing *wallet.Service
	keys    *int
}

func newID() string { return uuid.NewV7().String() }

func setup(t *testing.T, h Harness) *env {
	t.Helper()
	if err := h.Store.Seed(context.Background(), wallet.SeedAccounts); err != nil {
		t.Fatalf("seed: %v", err)
	}
	clk := &clock{now: time.Date(2026, 11, 30, 3, 0, 0, 0, time.UTC), every: 1}
	t.Cleanup(func() { CheckLedger(t, h) })
	return &env{
		t:       t,
		h:       h,
		clock:   clk,
		svc:     wallet.New(h.Store, clk.Now, newID),
		failing: wallet.New(FailCredit{h.Store}, clk.Now, newID),
		keys:    new(int),
	}
}

// with returns a copy of e that reports to t and shares e's store, clock and keys.
func (e *env) with(t *testing.T) *env {
	c := *e
	c.t = t
	return &c
}

func (e *env) key() wallet.IdempotencyKey {
	*e.keys++
	return wallet.IdempotencyKey(fmt.Sprintf("key-%04d", *e.keys))
}

func (e *env) snap() State {
	e.t.Helper()
	s, err := e.h.Snapshot(context.Background())
	if err != nil {
		e.t.Fatalf("snapshot: %v", err)
	}
	return s
}

func balances(s State) map[wallet.AccountID]wallet.Satang {
	out := make(map[wallet.AccountID]wallet.Satang, len(s.Accounts))
	for _, a := range s.Accounts {
		out[a.ID] = a.Balance
	}
	return out
}

// sameState fails unless balances, the entry count and the record count are unchanged.
func (e *env) sameState(before State) {
	e.t.Helper()
	unchanged(e.t, before, e.snap())
}

func unchanged(t testing.TB, before, after State) {
	t.Helper()
	bb, ab := balances(before), balances(after)
	for id, b := range bb {
		if ab[id] != b {
			t.Errorf("balance of %s changed from %d to %d", id, b, ab[id])
		}
	}
	if len(after.Entries) != len(before.Entries) {
		t.Errorf("entry count changed from %d to %d", len(before.Entries), len(after.Entries))
	}
	if after.Records != before.Records {
		t.Errorf("record count changed from %d to %d", before.Records, after.Records)
	}
}

// command is one money-moving request in a shape every rule test can build.
type command struct {
	op     wallet.Operation
	user   wallet.AccountID
	to     wallet.AccountID
	key    wallet.IdempotencyKey
	amount wallet.Satang
}

func (c command) run(svc *wallet.Service) (wallet.Receipt, error) {
	ctx := context.Background()
	switch c.op {
	case wallet.OpTopUp:
		return svc.TopUp(ctx, wallet.TopUp{User: c.user, Key: c.key, Amount: c.amount})
	case wallet.OpTransfer:
		return svc.Transfer(ctx, wallet.Transfer{User: c.user, Key: c.key, To: c.to, Amount: c.amount})
	case wallet.OpPayment:
		return svc.Pay(ctx, wallet.Pay{User: c.user, Key: c.key, Payee: c.to, Amount: c.amount})
	}
	panic("storetest: unknown operation " + string(c.op))
}

func (e *env) must(c command) wallet.Receipt {
	e.t.Helper()
	r, err := c.run(e.svc)
	if err != nil {
		e.t.Fatalf("%+v: %v", c, err)
	}
	return r
}

func (e *env) topUp(user wallet.AccountID, amount wallet.Satang) wallet.Receipt {
	e.t.Helper()
	return e.must(command{op: wallet.OpTopUp, user: user, key: e.key(), amount: amount})
}

// rejects runs c on svc, wants an error that matches want, and wants no write.
func (e *env) rejects(svc *wallet.Service, c command, want error) {
	e.t.Helper()
	before := e.snap()
	r, err := c.run(svc)
	if !errors.Is(err, want) {
		e.t.Errorf("%+v: got (%+v, %v), want %v", c, r, err, want)
	}
	e.sameState(before)
}

// recorder wraps a Store and records every id and key passed to any method.
type recorder struct {
	wallet.Store
	mu   sync.Mutex
	seen []string
}

func (r *recorder) note(vals ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seen = append(r.seen, vals...)
}

func (r *recorder) InTx(ctx context.Context, fn func(wallet.Tx) error) error {
	return r.Store.InTx(ctx, func(tx wallet.Tx) error { return fn(recordingTx{Tx: tx, r: r}) })
}

func (r *recorder) Account(ctx context.Context, id wallet.AccountID) (wallet.Account, bool, error) {
	r.note(string(id))
	return r.Store.Account(ctx, id)
}

func (r *recorder) History(ctx context.Context, id wallet.AccountID, limit int, before *wallet.Cursor) ([]wallet.HistoryItem, error) {
	r.note(string(id))
	return r.Store.History(ctx, id, limit, before)
}

type recordingTx struct {
	wallet.Tx
	r *recorder
}

func (t recordingTx) LockAccounts(ctx context.Context, ids ...wallet.AccountID) (map[wallet.AccountID]wallet.Account, error) {
	for _, id := range ids {
		t.r.note(string(id))
	}
	return t.Tx.LockAccounts(ctx, ids...)
}

func (t recordingTx) Idempotency(ctx context.Context, user wallet.AccountID, key wallet.IdempotencyKey) (wallet.IdempotencyRecord, bool, error) {
	t.r.note(string(user), string(key))
	return t.Tx.Idempotency(ctx, user, key)
}

func (t recordingTx) Post(ctx context.Context, e wallet.Entry) (wallet.Satang, error) {
	t.r.note(string(e.Account), string(e.Counterparty))
	return t.Tx.Post(ctx, e)
}

func (t recordingTx) SaveIdempotency(ctx context.Context, rec wallet.IdempotencyRecord) error {
	t.r.note(string(rec.User), string(rec.Key), string(rec.Counterparty))
	return t.Tx.SaveIdempotency(ctx, rec)
}
