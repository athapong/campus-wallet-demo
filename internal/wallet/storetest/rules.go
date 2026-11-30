package storetest

import (
	"context"
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/athapong/campus-wallet-demo/internal/wallet"
)

const (
	stuA     wallet.AccountID = "stu-001"
	stuB     wallet.AccountID = "stu-002"
	stuC     wallet.AccountID = "stu-003"
	canteen  wallet.AccountID = "mer-canteen"
	bookshop wallet.AccountID = "mer-bookstore"
	water    wallet.AccountID = "bill-water"
	electric wallet.AccountID = "bill-electric"
)

var rules = []struct {
	name string
	fn   func(*testing.T, *env)
}{
	{"InsufficientFunds_NoWrites", insufficientFundsNoWrites},
	{"Idempotency_Replay", idempotencyReplay},
	{"Idempotency_Conflict", idempotencyConflict},
	{"Idempotency_ScopedPerUser", idempotencyScopedPerUser},
	{"ForcedCreditFailure_RollsBack", forcedCreditFailureRollsBack},
	{"RandomOperations_LedgerBalanced", randomOperationsLedgerBalanced},
	{"Validation", validation},
	{"HostileInputs", hostileInputs},
	{"History_Paging", historyPaging},
	{"History_Items", historyItems},
	{"Authenticate", authenticate},
	{"Directory", directory},
}

// AC1: a debit above the balance returns ErrInsufficientFunds and writes nothing.
func insufficientFundsNoWrites(t *testing.T, e *env) {
	e.topUp(stuA, 1_000)
	transfer := command{op: wallet.OpTransfer, user: stuA, to: stuB, key: e.key(), amount: 1_500}
	pay := command{op: wallet.OpPayment, user: stuA, to: canteen, key: e.key(), amount: 1_001}
	e.rejects(e.svc, transfer, wallet.ErrInsufficientFunds)
	e.rejects(e.svc, pay, wallet.ErrInsufficientFunds)

	// No record was stored, so the same key runs again once the money is there.
	e.topUp(stuA, 1_000)
	r := e.must(transfer)
	if r.Replayed || r.Balance != 500 {
		t.Errorf("retry after top up: got %+v, want balance 500 and not replayed", r)
	}
}

// AC2: the same key and payload return the stored result and move no money.
func idempotencyReplay(t *testing.T, e *env) {
	e.topUp(stuA, 10_000)
	for _, c := range []command{
		{op: wallet.OpTransfer, user: stuA, to: stuB, key: e.key(), amount: 1_500},
		{op: wallet.OpTopUp, user: stuA, key: e.key(), amount: 700},
		{op: wallet.OpPayment, user: stuA, to: water, key: e.key(), amount: 300},
	} {
		first := e.must(c)
		if first.Replayed || first.TransactionID == "" {
			t.Errorf("%s first call: got %+v", c.op, first)
		}
		e.topUp(stuA, 1) // the stored balance, not the current one, comes back
		before := e.snap()
		again := e.must(c)
		want := wallet.Receipt{TransactionID: first.TransactionID, Balance: first.Balance, Replayed: true}
		if again != want {
			t.Errorf("%s replay: got %+v, want %+v", c.op, again, want)
		}
		e.sameState(before)
	}
}

// AC3: the same key with any other payload is a conflict, checked before every payload rule.
func idempotencyConflict(t *testing.T, e *env) {
	e.topUp(stuA, 10_000)
	k := e.key()
	e.must(command{op: wallet.OpTransfer, user: stuA, to: stuB, key: k, amount: 1_000})
	for name, c := range map[string]command{
		"other amount":       {op: wallet.OpTransfer, user: stuA, to: stuB, key: k, amount: 2_000},
		"other counterparty": {op: wallet.OpTransfer, user: stuA, to: stuC, key: k, amount: 1_000},
		"payment":            {op: wallet.OpPayment, user: stuA, to: canteen, key: k, amount: 1_000},
		"top up":             {op: wallet.OpTopUp, user: stuA, key: k, amount: 1_000},
		"transfer to self":   {op: wallet.OpTransfer, user: stuA, to: stuA, key: k, amount: 1_000},
		"amount 0":           {op: wallet.OpTransfer, user: stuA, to: stuB, key: k, amount: 0},
		"amount -1":          {op: wallet.OpTransfer, user: stuA, to: stuB, key: k, amount: -1},
		"over the balance":   {op: wallet.OpTransfer, user: stuA, to: stuB, key: k, amount: 1_000_000},
		"unknown payee":      {op: wallet.OpPayment, user: stuA, to: "mer-nowhere", key: k, amount: 1_000},
	} {
		t.Run(name, func(t *testing.T) {
			e.with(t).rejects(e.svc, c, wallet.ErrIdempotencyConflict)
		})
	}
}

// AC4: keys are scoped per user.
func idempotencyScopedPerUser(t *testing.T, e *env) {
	e.topUp(stuA, 5_000)
	e.topUp(stuB, 5_000)
	k := e.key()
	a := e.must(command{op: wallet.OpTransfer, user: stuA, to: stuC, key: k, amount: 1_000})
	before := e.snap()
	b := e.must(command{op: wallet.OpTransfer, user: stuB, to: stuC, key: k, amount: 1_000})
	if b.Replayed || b.TransactionID == a.TransactionID || b.Balance != 4_000 {
		t.Errorf("B with A's key: got %+v, want a fresh transfer leaving 4000", b)
	}
	after := e.snap()
	if got := len(after.Entries) - len(before.Entries); got != 2 {
		t.Errorf("B's transfer wrote %d entries, want 2", got)
	}
	if after.Records != before.Records+1 {
		t.Errorf("B's transfer stored %d records, want 1", after.Records-before.Records)
	}
	if bal := balances(after)[stuC]; bal != 2_000 {
		t.Errorf("stu-003 balance %d, want 2000", bal)
	}
}

// AC5: a failed credit after the debit rolls back the debit, the entries and the record.
func forcedCreditFailureRollsBack(t *testing.T, e *env) {
	e.topUp(stuA, 5_000)
	for _, c := range []command{
		{op: wallet.OpTransfer, user: stuA, to: stuB, key: e.key(), amount: 1_200},
		{op: wallet.OpPayment, user: stuA, to: electric, key: e.key(), amount: 800},
	} {
		e.rejects(e.failing, c, ErrForcedCredit)
		r := e.must(c)
		if r.Replayed {
			t.Errorf("%s retry after rollback was replayed, want a fresh run", c.op)
		}
	}
	if got := balances(e.snap()); got[stuA] != 3_000 || got[stuB] != 1_200 || got[electric] != 800 {
		t.Errorf("balances after retries: %v", got)
	}
}

// AC6: 500 seeded random operations keep every balance equal to its ledger and to a model.
func randomOperationsLedgerBalanced(t *testing.T, e *env) {
	rng := rand.New(rand.NewPCG(2026, 1130))
	students := []wallet.AccountID{stuA, stuB, stuC}
	payees := []wallet.AccountID{canteen, bookshop, water, electric}
	model := map[wallet.AccountID]wallet.Satang{}
	type done struct {
		c command
		r wallet.Receipt
	}
	var history []done
	counts := map[string]int{}
	pick := func(ids []wallet.AccountID) wallet.AccountID { return ids[rng.IntN(len(ids))] }
	amount := func(limit wallet.Satang) wallet.Satang { return 1 + wallet.Satang(rng.Int64N(int64(limit))) }
	kinds := []string{"topup", "transfer", "payment", "replay", "conflict", "insufficient", "forced"}
	fails := func(i int, svc *wallet.Service, c command, want error) {
		if r, err := c.run(svc); !errors.Is(err, want) {
			t.Fatalf("op %d %+v: got (%+v, %v), want %v", i, c, r, err, want)
		}
	}

	prev := e.snap()
	for i := range 500 {
		user := pick(students)
		kind := kinds[rng.IntN(len(kinds))]
		if model[user] == 0 && (kind == "transfer" || kind == "payment" || kind == "forced") {
			kind = "topup"
		}
		if len(history) == 0 && (kind == "replay" || kind == "conflict") {
			kind = "topup"
		}
		counts[kind]++

		switch kind {
		case "topup", "transfer", "payment":
			c := command{op: wallet.OpTopUp, user: user, key: e.key(), amount: amount(100_000)}
			switch kind {
			case "transfer":
				c.op, c.to, c.amount = wallet.OpTransfer, pick(others(students, user)), amount(model[user])
			case "payment":
				c.op, c.to, c.amount = wallet.OpPayment, pick(payees), amount(model[user])
			}
			r := e.must(c)
			if c.op == wallet.OpTopUp {
				model[c.user] += c.amount
			} else {
				model[c.user] -= c.amount
				model[c.to] += c.amount
			}
			if r.Balance != model[c.user] {
				t.Fatalf("op %d %+v: receipt balance %d, model %d", i, c, r.Balance, model[c.user])
			}
			history = append(history, done{c, r})
		case "replay":
			d := history[rng.IntN(len(history))]
			r := e.must(d.c)
			if want := (wallet.Receipt{TransactionID: d.r.TransactionID, Balance: d.r.Balance, Replayed: true}); r != want {
				t.Fatalf("op %d replay of %+v: got %+v, want %+v", i, d.c, r, want)
			}
		case "conflict":
			c := history[rng.IntN(len(history))].c
			c.amount++
			fails(i, e.svc, c, wallet.ErrIdempotencyConflict)
		case "insufficient":
			c := command{op: wallet.OpTransfer, user: user, to: pick(payees), key: e.key(), amount: model[user] + 1}
			if rng.IntN(2) == 0 {
				c.op = wallet.OpPayment
			} else {
				c.to = pick(others(students, user))
			}
			fails(i, e.svc, c, wallet.ErrInsufficientFunds)
		case "forced":
			c := command{op: wallet.OpPayment, user: user, to: pick(payees), key: e.key(), amount: amount(model[user])}
			if rng.IntN(2) == 0 {
				c.op, c.to = wallet.OpTransfer, pick(others(students, user))
			}
			fails(i, e.failing, c, ErrForcedCredit)
		}

		// One snapshot per operation serves the ledger check, the model
		// check and, for an operation that must not write, the no-write check.
		cur := e.snap()
		CheckState(t, cur)
		for id, b := range balances(cur) {
			if b != model[id] {
				t.Fatalf("op %d (%s): %s balance %d, model %d", i, kind, id, b, model[id])
			}
		}
		if kind != "topup" && kind != "transfer" && kind != "payment" {
			unchanged(t, prev, cur)
		}
		prev = cur
	}
	t.Logf("operation mix: %v", counts)
	for _, k := range kinds {
		if counts[k] == 0 {
			t.Errorf("the seed never ran a %s", k)
		}
	}
}

// AC7: amount, self transfer, counterparty kind and caller kind rules.
func validation(t *testing.T, e *env) {
	e.topUp(stuA, 10_000)
	for _, tc := range []struct {
		name string
		c    command
		want error
	}{
		{"top up amount 0", command{op: wallet.OpTopUp, user: stuA, amount: 0}, wallet.ErrInvalidAmount},
		{"transfer amount -1", command{op: wallet.OpTransfer, user: stuA, to: stuB, amount: -1}, wallet.ErrInvalidAmount},
		{"payment over MaxAmount", command{op: wallet.OpPayment, user: stuA, to: canteen, amount: wallet.MaxAmount + 1}, wallet.ErrInvalidAmount},
		{"top up over MaxAmount", command{op: wallet.OpTopUp, user: stuA, amount: wallet.MaxAmount + 1}, wallet.ErrInvalidAmount},
		{"transfer to self", command{op: wallet.OpTransfer, user: stuA, to: stuA, amount: 100}, wallet.ErrSelfTransfer},
		{"transfer to a merchant", command{op: wallet.OpTransfer, user: stuA, to: canteen, amount: 100}, wallet.ErrNotFound},
		{"payment to a student", command{op: wallet.OpPayment, user: stuA, to: stuB, amount: 100}, wallet.ErrNotFound},
		{"unknown payee", command{op: wallet.OpPayment, user: stuA, to: "mer-nowhere", amount: 100}, wallet.ErrNotFound},
		{"unknown recipient", command{op: wallet.OpTransfer, user: stuA, to: "stu-999", amount: 100}, wallet.ErrNotFound},
		{"merchant as caller", command{op: wallet.OpTopUp, user: canteen, amount: 100}, wallet.ErrUnauthenticated},
		{"biller as caller", command{op: wallet.OpPayment, user: water, to: canteen, amount: 100}, wallet.ErrUnauthenticated},
		{"unknown caller", command{op: wallet.OpTopUp, user: "stu-999", amount: 100}, wallet.ErrUnauthenticated},
		{"empty key", command{op: wallet.OpTopUp, user: stuA, amount: 100}, wallet.ErrMissingIdempotencyKey},
		{"empty caller", command{op: wallet.OpTopUp, user: "", amount: 100}, wallet.ErrUnauthenticated},
		{"empty recipient", command{op: wallet.OpTransfer, user: stuA, to: "", amount: 100}, wallet.ErrNotFound},
		{"empty payee", command{op: wallet.OpPayment, user: stuA, to: "", amount: 100}, wallet.ErrNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := e.with(t)
			if !errors.Is(tc.want, wallet.ErrMissingIdempotencyKey) {
				tc.c.key = e.key()
			}
			e.rejects(e.svc, tc.c, tc.want)
		})
	}
	// The largest amount is allowed.
	e.must(command{op: wallet.OpTopUp, user: stuB, key: e.key(), amount: wallet.MaxAmount})
}

// AC8: hostile ids and keys get the same answer on every adapter and never reach the store.
func hostileInputs(t *testing.T, e *env) {
	e.topUp(stuA, 10_000)
	rec := &recorder{Store: e.h.Store}
	svc := wallet.New(rec, e.clock.Now, newID)
	ctx := context.Background()
	hostile := []string{"stu-001\x00", "\xff", strings.Repeat("a", 300), "stu-001\n"}

	for _, v := range hostile {
		id, key := wallet.AccountID(v), wallet.IdempotencyKey(v)
		for _, tc := range []struct {
			name string
			c    command
			want error
		}{
			{"caller of a top up", command{op: wallet.OpTopUp, user: id, key: e.key(), amount: 100}, wallet.ErrUnauthenticated},
			{"caller of a transfer", command{op: wallet.OpTransfer, user: id, to: stuB, key: e.key(), amount: 100}, wallet.ErrUnauthenticated},
			{"caller of a payment", command{op: wallet.OpPayment, user: id, to: canteen, key: e.key(), amount: 100}, wallet.ErrUnauthenticated},
			{"recipient", command{op: wallet.OpTransfer, user: stuA, to: id, key: e.key(), amount: 100}, wallet.ErrNotFound},
			{"payee", command{op: wallet.OpPayment, user: stuA, to: id, key: e.key(), amount: 100}, wallet.ErrNotFound},
			{"key", command{op: wallet.OpTopUp, user: stuA, key: key, amount: 100}, wallet.ErrInvalidRequest},
		} {
			e.rejects(svc, tc.c, tc.want)
		}
		if _, err := svc.Authenticate(ctx, id); !errors.Is(err, wallet.ErrUnauthenticated) {
			t.Errorf("Authenticate(%q): got %v, want unauthenticated", v, err)
		}
		if _, _, err := svc.History(ctx, id, 20, nil); !errors.Is(err, wallet.ErrUnauthenticated) {
			t.Errorf("History(%q): got %v, want unauthenticated", v, err)
		}
		if _, err := svc.Directory(ctx, id); !errors.Is(err, wallet.ErrUnauthenticated) {
			t.Errorf("Directory(%q): got %v, want unauthenticated", v, err)
		}
	}

	// The longest valid key works, so the limit is not off by one.
	long := wallet.IdempotencyKey(strings.Repeat("k", 255))
	if _, err := svc.TopUp(ctx, wallet.TopUp{User: stuA, Key: long, Amount: 1}); err != nil {
		t.Errorf("255-byte key: %v", err)
	}

	for _, s := range rec.seen {
		for _, v := range hostile {
			if strings.Contains(s, v) {
				t.Errorf("hostile value %q reached the store as %q", v, s)
			}
		}
	}
	if len(rec.seen) == 0 {
		t.Error("the recorder saw no store call, so it proves nothing")
	}
}

// AC9: following the cursor in pages of 50 walks the full history once, newest first.
func historyPaging(t *testing.T, e *env) {
	e.clock.every = 3 // equal timestamps, so the entry id must break ties
	ctx := context.Background()
	for _, tc := range []struct {
		user  wallet.AccountID
		n     int
		sizes []int
	}{
		{stuA, 120, []int{50, 50, 20}},
		{stuB, 100, []int{50, 50}},
	} {
		for i := 1; i <= tc.n; i++ {
			e.topUp(tc.user, wallet.Satang(i))
		}
		var got []wallet.Satang
		var sizes []int
		var before *wallet.Cursor
		for page := 0; ; page++ {
			if page > tc.n {
				t.Fatalf("%s: the cursor never ended", tc.user)
			}
			items, next, err := e.svc.History(ctx, tc.user, 50, before)
			if err != nil {
				t.Fatalf("%s page %d: %v", tc.user, page, err)
			}
			sizes = append(sizes, len(items))
			for _, it := range items {
				got = append(got, it.Amount)
			}
			if next == nil {
				break
			}
			before = next
		}
		want := make([]wallet.Satang, tc.n)
		for i := range want {
			want[i] = wallet.Satang(tc.n - i)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: amounts %v, want %d down to 1", tc.user, got, tc.n)
		}
		if !slices.Equal(sizes, tc.sizes) {
			t.Errorf("%s: page sizes %v, want %v", tc.user, sizes, tc.sizes)
		}
	}
	for _, limit := range []int{0, -1, wallet.MaxHistoryLimit + 1} {
		if _, _, err := e.svc.History(ctx, stuA, limit, nil); !errors.Is(err, wallet.ErrInvalidRequest) {
			t.Errorf("limit %d: got %v, want invalid_request", limit, err)
		}
	}
}

// History items carry the type, the signed amount and the counterparty.
func historyItems(t *testing.T, e *env) {
	top := e.topUp(stuA, 5_000)
	tr := e.must(command{op: wallet.OpTransfer, user: stuA, to: stuB, key: e.key(), amount: 1_500})
	pay := e.must(command{op: wallet.OpPayment, user: stuA, to: water, key: e.key(), amount: 200})

	items, next, err := e.svc.History(context.Background(), stuA, 20, nil)
	if err != nil || next != nil {
		t.Fatalf("History: next %v, err %v", next, err)
	}
	type view struct {
		id     string
		typ    wallet.EntryType
		amount wallet.Satang
		cp     wallet.AccountID
		name   string
	}
	var got []view
	for _, it := range items {
		v := view{id: it.TransactionID, typ: it.Type, amount: it.Amount}
		if it.CounterpartyAccount != nil {
			v.cp, v.name = it.CounterpartyAccount.ID, it.CounterpartyAccount.Name
		}
		got = append(got, v)
	}
	want := []view{
		{pay.TransactionID, wallet.EntryPayment, -200, water, "ค่าน้ำ (demo)"},
		{tr.TransactionID, wallet.EntryTransferOut, -1_500, stuB, "Demo Student B"},
		{top.TransactionID, wallet.EntryTopUp, 5_000, "", ""},
	}
	if !slices.Equal(got, want) {
		t.Errorf("stu-001 history:\n got %+v\nwant %+v", got, want)
	}

	items, _, err = e.svc.History(context.Background(), stuB, 20, nil)
	if err != nil || len(items) != 1 || items[0].Type != wallet.EntryTransferIn || items[0].Amount != 1_500 ||
		items[0].CounterpartyAccount == nil || items[0].CounterpartyAccount.ID != stuA {
		t.Errorf("stu-002 history: %+v, err %v", items, err)
	}
}

func authenticate(t *testing.T, e *env) {
	ctx := context.Background()
	a, err := e.svc.Authenticate(ctx, stuB)
	if err != nil || a.ID != stuB || a.Kind != wallet.KindUser || a.Name != "Demo Student B" {
		t.Errorf("Authenticate(stu-002): %+v, %v", a, err)
	}
	// Only students sign in, so only students read history or the directory.
	for _, id := range []wallet.AccountID{canteen, water, "stu-999", ""} {
		if _, err := e.svc.Authenticate(ctx, id); !errors.Is(err, wallet.ErrUnauthenticated) {
			t.Errorf("Authenticate(%q): got %v, want unauthenticated", id, err)
		}
		if _, _, err := e.svc.History(ctx, id, 20, nil); !errors.Is(err, wallet.ErrUnauthenticated) {
			t.Errorf("History(%q): got %v, want unauthenticated", id, err)
		}
		if _, err := e.svc.Directory(ctx, id); !errors.Is(err, wallet.ErrUnauthenticated) {
			t.Errorf("Directory(%q): got %v, want unauthenticated", id, err)
		}
	}
}

func directory(t *testing.T, e *env) {
	got, err := e.svc.Directory(context.Background(), stuA)
	if err != nil {
		t.Fatalf("Directory: %v", err)
	}
	var ids []wallet.AccountID
	for _, a := range got {
		ids = append(ids, a.ID)
	}
	want := []wallet.AccountID{electric, water, bookshop, canteen, stuB, stuC}
	if !slices.Equal(ids, want) {
		t.Errorf("Directory(stu-001): %v, want %v", ids, want)
	}
}

func others(ids []wallet.AccountID, not wallet.AccountID) []wallet.AccountID {
	return slices.DeleteFunc(slices.Clone(ids), func(id wallet.AccountID) bool { return id == not })
}
