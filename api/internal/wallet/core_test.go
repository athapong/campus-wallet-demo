package wallet_test

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"campuswallet/api/internal/wallet"
)

func TestParseAmount(t *testing.T) {
	cases := []struct {
		raw  string
		want int64
		err  error
	}{
		{`1`, 1, nil},
		{`4500`, 4500, nil},
		{`100000000`, 100_000_000, nil},
		{`100000001`, 0, wallet.ErrInvalidAmount},
		{`0`, 0, wallet.ErrInvalidAmount},
		{`-1`, 0, wallet.ErrInvalidAmount},
		{`"100"`, 0, wallet.ErrInvalidAmount},
		{`1.5`, 0, wallet.ErrInvalidAmount},
		{`1e3`, 0, wallet.ErrInvalidAmount},
		{`1.0`, 0, wallet.ErrInvalidAmount},
		{`null`, 0, wallet.ErrInvalidAmount},
		{`true`, 0, wallet.ErrInvalidAmount},
		{``, 0, wallet.ErrInvalidAmount},
		{` 5`, 0, wallet.ErrInvalidAmount},
		{`99999999999999999999`, 0, wallet.ErrInvalidAmount},
		{`9223372036854775807`, 0, wallet.ErrInvalidAmount},
	}
	for _, tc := range cases {
		got, err := wallet.ParseAmount(json.RawMessage(tc.raw))
		if got != tc.want || !errors.Is(err, tc.err) || (tc.err == nil && err != nil) {
			t.Errorf("ParseAmount(%q) = %d, %v; want %d, %v", tc.raw, got, err, tc.want, tc.err)
		}
	}
	if wallet.MaxAmount != 100_000_000 {
		t.Errorf("MaxAmount = %d, want 100000000", wallet.MaxAmount)
	}
}

func TestValidateIdempotencyKey(t *testing.T) {
	cases := []struct {
		key string
		err error
	}{
		{"k", nil},
		{"0b6f6c2e-6a43-4f4a-9a0e-3c1f0e8d2a11", nil},
		{"~ !", nil},
		{strings.Repeat("a", 255), nil},
		{"", wallet.ErrMissingKey},
		{strings.Repeat("a", 256), wallet.ErrInvalidRequest},
		{"tab\there", wallet.ErrInvalidRequest},
		{"line\n", wallet.ErrInvalidRequest},
		{"คีย์", wallet.ErrInvalidRequest},
		{"del\x7f", wallet.ErrInvalidRequest},
	}
	for _, tc := range cases {
		err := wallet.ValidateIdempotencyKey(tc.key)
		if !errors.Is(err, tc.err) || (tc.err == nil && err != nil) {
			t.Errorf("ValidateIdempotencyKey(%q) = %v, want %v", tc.key, err, tc.err)
		}
	}
}

func TestFingerprint(t *testing.T) {
	transfer := wallet.Command{Actor: "stu-001", IdempotencyKey: "k1", Kind: wallet.KindTransfer, Counterparty: "stu-002", Amount: 150000}
	if got := hex.EncodeToString(sumOf(wallet.Fingerprint(transfer))); got != "b122548c53574d56c77d7bc0a1c6263de2037d2c4471c36e721aa0350a7d26f6" {
		t.Errorf("Fingerprint(transfer) = %s", got)
	}
	top := wallet.Command{Actor: "stu-001", IdempotencyKey: "k1", Kind: wallet.KindTopup, Amount: 50000}
	if got := hex.EncodeToString(sumOf(wallet.Fingerprint(top))); got != "f47e128b2782c377d684a94edac791a0152cf40c323704ee583d15310190152e" {
		t.Errorf("Fingerprint(topup) = %s", got)
	}

	other := transfer
	other.Actor, other.IdempotencyKey = "stu-003", "another"
	if wallet.Fingerprint(other) != wallet.Fingerprint(transfer) {
		t.Error("Fingerprint must ignore actor and key")
	}
	for _, change := range []func(*wallet.Command){
		func(c *wallet.Command) { c.Amount = 150001 },
		func(c *wallet.Command) { c.Counterparty = "stu-003" },
		func(c *wallet.Command) { c.Kind = wallet.KindPayment },
	} {
		c := transfer
		change(&c)
		if wallet.Fingerprint(c) == wallet.Fingerprint(transfer) {
			t.Errorf("Fingerprint(%+v) equals the original", c)
		}
	}
}

func sumOf(b [32]byte) []byte { return b[:] }

func TestPlan(t *testing.T) {
	user := &wallet.Account{ID: "stu-002", Kind: wallet.AccountUser, Name: "Demo Student B"}
	merchant := &wallet.Account{ID: "mer-canteen", Kind: wallet.AccountMerchant, Name: "โรงอาหารกลาง (demo)"}
	biller := &wallet.Account{ID: "bill-water", Kind: wallet.AccountBiller, Name: "ค่าน้ำ (demo)"}
	system := &wallet.Account{ID: "sys-topup", Kind: wallet.AccountSystem, Name: "Simulated top-up source"}
	selfUser := &wallet.Account{ID: "stu-001", Kind: wallet.AccountUser, Name: "Demo Student A"}

	cmd := func(kind wallet.Kind, cp wallet.AccountID, amount int64) wallet.Command {
		return wallet.Command{Actor: "stu-001", IdempotencyKey: "k1", Kind: kind, Counterparty: cp, Amount: amount}
	}
	cases := []struct {
		name    string
		c       wallet.Command
		balance int64
		cp      *wallet.Account
		want    wallet.Posting
		err     error
	}{
		{"topup from zero", cmd(wallet.KindTopup, "", 50000), 0, nil,
			wallet.Posting{Debit: "sys-topup", Credit: "stu-001", Amount: 50000, ActorBalance: 50000}, nil},
		{"topup adds to balance", cmd(wallet.KindTopup, "", 1), 99, nil,
			wallet.Posting{Debit: "sys-topup", Credit: "stu-001", Amount: 1, ActorBalance: 100}, nil},
		{"transfer to user", cmd(wallet.KindTransfer, "stu-002", 150000), 200000, user,
			wallet.Posting{Debit: "stu-001", Credit: "stu-002", Amount: 150000, ActorBalance: 50000}, nil},
		{"transfer exact balance", cmd(wallet.KindTransfer, "stu-002", 4500), 4500, user,
			wallet.Posting{Debit: "stu-001", Credit: "stu-002", Amount: 4500, ActorBalance: 0}, nil},
		{"transfer one satang short", cmd(wallet.KindTransfer, "stu-002", 150000), 149999, user, wallet.Posting{}, wallet.ErrInsufficientFunds},
		{"transfer to merchant", cmd(wallet.KindTransfer, "mer-canteen", 100), 1000, merchant, wallet.Posting{}, wallet.ErrNotFound},
		{"transfer to system", cmd(wallet.KindTransfer, "sys-topup", 100), 1000, system, wallet.Posting{}, wallet.ErrNotFound},
		{"transfer to unknown", cmd(wallet.KindTransfer, "stu-999", 100), 1000, nil, wallet.Posting{}, wallet.ErrNotFound},
		{"transfer to unknown beats insufficient", cmd(wallet.KindTransfer, "stu-999", 100), 0, nil, wallet.Posting{}, wallet.ErrNotFound},
		{"transfer to self", cmd(wallet.KindTransfer, "stu-001", 100), 1000, selfUser, wallet.Posting{}, wallet.ErrSelfTransfer},
		{"self beats insufficient", cmd(wallet.KindTransfer, "stu-001", 100), 0, selfUser, wallet.Posting{}, wallet.ErrSelfTransfer},
		{"payment to merchant", cmd(wallet.KindPayment, "mer-canteen", 4500), 10000, merchant,
			wallet.Posting{Debit: "stu-001", Credit: "mer-canteen", Amount: 4500, ActorBalance: 5500}, nil},
		{"payment to biller", cmd(wallet.KindPayment, "bill-water", 12000), 12000, biller,
			wallet.Posting{Debit: "stu-001", Credit: "bill-water", Amount: 12000, ActorBalance: 0}, nil},
		{"payment from empty wallet", cmd(wallet.KindPayment, "bill-water", 1), 0, biller, wallet.Posting{}, wallet.ErrInsufficientFunds},
		{"payment to user", cmd(wallet.KindPayment, "stu-002", 100), 1000, user, wallet.Posting{}, wallet.ErrNotFound},
		{"payment to system", cmd(wallet.KindPayment, "sys-topup", 100), 1000, system, wallet.Posting{}, wallet.ErrNotFound},
		{"payment to unknown", cmd(wallet.KindPayment, "mer-nowhere", 100), 1000, nil, wallet.Posting{}, wallet.ErrNotFound},
		{"payment to self", cmd(wallet.KindPayment, "stu-001", 100), 1000, selfUser, wallet.Posting{}, wallet.ErrSelfTransfer},
		{"zero amount", cmd(wallet.KindTopup, "", 0), 0, nil, wallet.Posting{}, wallet.ErrInvalidAmount},
		{"negative amount", cmd(wallet.KindTransfer, "stu-002", -5), 1000, user, wallet.Posting{}, wallet.ErrInvalidAmount},
		{"amount over cap", cmd(wallet.KindTopup, "", wallet.MaxAmount+1), 0, nil, wallet.Posting{}, wallet.ErrInvalidAmount},
		{"amount at cap", cmd(wallet.KindTopup, "", wallet.MaxAmount), 0, nil,
			wallet.Posting{Debit: "sys-topup", Credit: "stu-001", Amount: 100_000_000, ActorBalance: 100_000_000}, nil},
		{"unknown kind", cmd("refund", "stu-002", 100), 1000, user, wallet.Posting{}, wallet.ErrInvalidRequest},
		{"topup with counterparty", cmd(wallet.KindTopup, "stu-002", 100), 0, user, wallet.Posting{}, wallet.ErrInvalidRequest},
		{"transfer without counterparty", cmd(wallet.KindTransfer, "", 100), 1000, nil, wallet.Posting{}, wallet.ErrInvalidRequest},
		{"missing key", wallet.Command{Actor: "stu-001", Kind: wallet.KindTopup, Amount: 100}, 0, nil, wallet.Posting{}, wallet.ErrMissingKey},
		{"missing key beats invalid amount", wallet.Command{Actor: "stu-001", Kind: wallet.KindTopup, Amount: 0}, 0, nil, wallet.Posting{}, wallet.ErrMissingKey},
		{"topup without an actor is not a self transfer", wallet.Command{IdempotencyKey: "k1", Kind: wallet.KindTopup, Amount: 100}, 0, nil,
			wallet.Posting{Debit: "sys-topup", Credit: "", Amount: 100, ActorBalance: 100}, nil},
		{"invalid amount beats self transfer", cmd(wallet.KindTransfer, "stu-001", 0), 1000, selfUser, wallet.Posting{}, wallet.ErrInvalidAmount},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := wallet.Plan(tc.c, tc.balance, tc.cp)
			if !errors.Is(err, tc.err) || (tc.err == nil && err != nil) {
				t.Fatalf("err = %v, want %v", err, tc.err)
			}
			if got != tc.want {
				t.Errorf("posting = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestErrorCodes(t *testing.T) {
	got := map[string]string{}
	for _, e := range []*wallet.Error{
		wallet.ErrInvalidRequest, wallet.ErrInvalidAmount, wallet.ErrMissingKey, wallet.ErrUnauthenticated,
		wallet.ErrNotFound, wallet.ErrIdempotencyConflict, wallet.ErrInsufficientFunds, wallet.ErrSelfTransfer,
	} {
		got[string(e.Code)] = e.Error()
	}
	want := map[string]string{
		"invalid_request": "invalid_request", "invalid_amount": "invalid_amount",
		"missing_idempotency_key": "missing_idempotency_key", "unauthenticated": "unauthenticated",
		"not_found": "not_found", "idempotency_conflict": "idempotency_conflict",
		"insufficient_funds": "insufficient_funds", "self_transfer": "self_transfer",
	}
	if len(got) != len(want) {
		t.Fatalf("codes = %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("code %s: Error() = %q, want %q", k, got[k], v)
		}
	}
}
