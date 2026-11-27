package wallet_test

import (
	"context"
	"testing"
	"time"

	"campuswallet/api/internal/wallet"
)

func TestAuthenticate(t *testing.T) {
	svc, _ := newDB(t, 4)
	ctx := context.Background()
	for _, id := range []string{"stu-001", "stu-003", "mer-canteen", "bill-water"} {
		got, err := svc.Authenticate(ctx, id)
		if err != nil || got != wallet.AccountID(id) {
			t.Errorf("Authenticate(%q) = %q, %v; want %q", id, got, err, id)
		}
	}
	for _, id := range []string{"sys-topup", "stu-999", "", "STU-001"} {
		got, err := svc.Authenticate(ctx, id)
		if got != "" {
			t.Errorf("Authenticate(%q) = %q, want empty", id, got)
		}
		wantCode(t, err, wallet.ErrUnauthenticated)
	}
}

func TestExecuteRejectsSystemActor(t *testing.T) {
	svc, pool := newDB(t, 4)
	_, err := svc.Execute(context.Background(), topupCmd("sys-topup", "k1", 100))
	wantCode(t, err, wallet.ErrUnauthenticated)
	_, err = svc.Execute(context.Background(), topupCmd("stu-999", "k1", 100))
	wantCode(t, err, wallet.ErrUnauthenticated)
	if got := count(t, pool, `SELECT count(*) FROM transactions`); got != 0 {
		t.Errorf("transactions = %d, want 0", got)
	}
}

func TestSeedIdempotent(t *testing.T) {
	svc, pool := newDB(t, 4)
	ctx := context.Background()
	topup(t, svc, "stu-001", 12345)

	for range 2 {
		if err := wallet.Migrate(ctx, pool); err != nil {
			t.Fatalf("Migrate again: %v", err)
		}
	}
	if got := count(t, pool, `SELECT count(*) FROM accounts`); got != 8 {
		t.Errorf("accounts = %d, want 8", got)
	}
	if got := count(t, pool, `SELECT count(*) FROM schema_migrations`); got != 1 {
		t.Errorf("schema_migrations = %d, want 1", got)
	}
	if got := count(t, pool, `SELECT count(*) FROM ledger_entries`); got != 2 {
		t.Errorf("ledger entries = %d, want 2", got)
	}
	if got := balance(t, svc, "stu-001"); got != 12345 {
		t.Errorf("stu-001 = %d, want 12345", got)
	}
}

func TestAccounts(t *testing.T) {
	svc, _ := newDB(t, 4)
	got, err := svc.Accounts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []wallet.Account{
		{ID: "stu-001", Kind: wallet.AccountUser, Name: "Demo Student A"},
		{ID: "stu-002", Kind: wallet.AccountUser, Name: "Demo Student B"},
		{ID: "stu-003", Kind: wallet.AccountUser, Name: "Demo Student C"},
		{ID: "mer-bookstore", Kind: wallet.AccountMerchant, Name: "ร้านหนังสือ (demo)"},
		{ID: "mer-canteen", Kind: wallet.AccountMerchant, Name: "โรงอาหารกลาง (demo)"},
		{ID: "bill-electric", Kind: wallet.AccountBiller, Name: "ค่าไฟ (demo)"},
		{ID: "bill-water", Kind: wallet.AccountBiller, Name: "ค่าน้ำ (demo)"},
	}
	if len(got) != len(want) {
		t.Fatalf("Accounts = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Accounts[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestWallet(t *testing.T) {
	svc, _ := newDB(t, 4)
	ctx := context.Background()
	topup(t, svc, "stu-002", 125000)
	got, err := svc.Wallet(ctx, "stu-002")
	if err != nil {
		t.Fatal(err)
	}
	want := wallet.Wallet{
		Account:  wallet.Account{ID: "stu-002", Kind: wallet.AccountUser, Name: "Demo Student B"},
		Balance:  125000,
		Currency: "THB",
	}
	if got != want {
		t.Errorf("Wallet = %+v, want %+v", got, want)
	}
	_, err = svc.Wallet(ctx, "stu-999")
	wantCode(t, err, wallet.ErrNotFound)
}

func TestHistory(t *testing.T) {
	svc, _ := newDB(t, 4)
	ctx := context.Background()
	before := time.Now().Add(-time.Minute)

	top := mustExec(t, svc, topupCmd("stu-001", "k1", 50000))
	tr := mustExec(t, svc, transfer("stu-001", "stu-002", "k2", 15000))
	bill := mustExec(t, svc, payment("stu-001", "bill-water", "k3", 4500))
	shop := mustExec(t, svc, payment("stu-001", "mer-canteen", "k4", 2000))
	back := mustExec(t, svc, transfer("stu-002", "stu-001", "k1", 1000))

	studentA := &wallet.Account{ID: "stu-001", Kind: wallet.AccountUser, Name: "Demo Student A"}
	studentB := &wallet.Account{ID: "stu-002", Kind: wallet.AccountUser, Name: "Demo Student B"}
	water := &wallet.Account{ID: "bill-water", Kind: wallet.AccountBiller, Name: "ค่าน้ำ (demo)"}
	canteen := &wallet.Account{ID: "mer-canteen", Kind: wallet.AccountMerchant, Name: "โรงอาหารกลาง (demo)"}

	type row struct {
		id     string
		typ    wallet.HistoryType
		amount int64
		cp     *wallet.Account
	}
	check := func(t *testing.T, viewer wallet.AccountID, limit int, want []row) {
		t.Helper()
		got, err := svc.History(ctx, viewer, limit)
		if err != nil {
			t.Fatal(err)
		}
		if got == nil || len(got) != len(want) {
			t.Fatalf("History(%s, %d) has %d items (nil=%v), want %d", viewer, limit, len(got), got == nil, len(want))
		}
		for i, w := range want {
			g := got[i]
			if g.ID != w.id || g.Type != w.typ || g.Amount != w.amount {
				t.Errorf("item %d = {%s %s %d}, want {%s %s %d}", i, g.ID, g.Type, g.Amount, w.id, w.typ, w.amount)
			}
			switch {
			case w.cp == nil && g.Counterparty != nil:
				t.Errorf("item %d counterparty = %+v, want nil", i, *g.Counterparty)
			case w.cp != nil && (g.Counterparty == nil || *g.Counterparty != *w.cp):
				t.Errorf("item %d counterparty = %v, want %+v", i, g.Counterparty, *w.cp)
			}
			if g.CreatedAt.Before(before) || g.CreatedAt.After(time.Now().Add(time.Minute)) {
				t.Errorf("item %d created_at = %v, not around now", i, g.CreatedAt)
			}
		}
	}

	t.Run("payer view newest first", func(t *testing.T) {
		check(t, "stu-001", 20, []row{
			{back.TransactionID, wallet.HistoryTransferIn, 1000, studentB},
			{shop.TransactionID, wallet.HistoryPayment, -2000, canteen},
			{bill.TransactionID, wallet.HistoryPayment, -4500, water},
			{tr.TransactionID, wallet.HistoryTransferOut, -15000, studentB},
			{top.TransactionID, wallet.HistoryTopup, 50000, nil},
		})
	})
	t.Run("limit", func(t *testing.T) {
		check(t, "stu-001", 2, []row{
			{back.TransactionID, wallet.HistoryTransferIn, 1000, studentB},
			{shop.TransactionID, wallet.HistoryPayment, -2000, canteen},
		})
	})
	t.Run("recipient view", func(t *testing.T) {
		check(t, "stu-002", 20, []row{
			{back.TransactionID, wallet.HistoryTransferOut, -1000, studentA},
			{tr.TransactionID, wallet.HistoryTransferIn, 15000, studentA},
		})
	})
	t.Run("payee view", func(t *testing.T) {
		check(t, "bill-water", 20, []row{{bill.TransactionID, wallet.HistoryPayment, 4500, studentA}})
	})
	t.Run("empty", func(t *testing.T) {
		check(t, "stu-003", 20, []row{})
	})
	t.Run("limit bounds", func(t *testing.T) {
		check(t, "stu-001", 100, []row{
			{back.TransactionID, wallet.HistoryTransferIn, 1000, studentB},
			{shop.TransactionID, wallet.HistoryPayment, -2000, canteen},
			{bill.TransactionID, wallet.HistoryPayment, -4500, water},
			{tr.TransactionID, wallet.HistoryTransferOut, -15000, studentB},
			{top.TransactionID, wallet.HistoryTopup, 50000, nil},
		})
		for _, bad := range []int{0, -1, 101} {
			_, err := svc.History(ctx, "stu-001", bad)
			wantCode(t, err, wallet.ErrInvalidRequest)
		}
	})
	if string(wallet.HistoryTopup) != "topup" || string(wallet.HistoryTransferIn) != "transfer_in" ||
		string(wallet.HistoryTransferOut) != "transfer_out" || string(wallet.HistoryPayment) != "payment" {
		t.Error("history type strings differ from the brief")
	}
}
