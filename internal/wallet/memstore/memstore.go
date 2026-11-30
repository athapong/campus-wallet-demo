// Package memstore is the in-memory fake of the wallet store port. One mutex
// serialises every transaction, and a transaction works on a copy of the state
// that replaces the state only on commit.
package memstore

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/athapong/campus-wallet-demo/internal/wallet"
)

type recordKey struct {
	user wallet.AccountID
	key  wallet.IdempotencyKey
}

type row struct {
	id int64
	wallet.Entry
}

type state struct {
	accounts map[wallet.AccountID]wallet.Account
	entries  []row
	records  map[recordKey]wallet.IdempotencyRecord
}

// clone copies the maps, and clips entries so an append on the copy never
// writes into the committed backing array.
func (s state) clone() state {
	return state{
		accounts: maps.Clone(s.accounts),
		entries:  slices.Clip(s.entries),
		records:  maps.Clone(s.records),
	}
}

type Store struct {
	mu sync.Mutex
	st state
}

func New() *Store {
	return &Store{st: state{
		accounts: map[wallet.AccountID]wallet.Account{},
		records:  map[recordKey]wallet.IdempotencyRecord{},
	}}
}

func (s *Store) InTx(_ context.Context, fn func(wallet.Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.st.clone()
	if err := fn(&tx{st: &next}); err != nil {
		return err
	}
	s.st = next
	return nil
}

func (s *Store) Account(_ context.Context, id wallet.AccountID) (wallet.Account, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.st.accounts[id]
	return a, ok, nil
}

func (s *Store) Accounts(_ context.Context) ([]wallet.Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.SortedFunc(maps.Values(s.st.accounts), func(a, b wallet.Account) int {
		return cmp.Compare(a.ID, b.ID)
	}), nil
}

func (s *Store) History(_ context.Context, id wallet.AccountID, limit int, before *wallet.Cursor) ([]wallet.HistoryItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var rows []row
	for _, r := range s.st.entries {
		if r.Account == id && (before == nil || older(r, *before)) {
			rows = append(rows, r)
		}
	}
	slices.SortFunc(rows, func(a, b row) int {
		if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
			return c
		}
		return cmp.Compare(b.id, a.id)
	})
	items := make([]wallet.HistoryItem, 0, min(limit, len(rows)))
	for _, r := range rows[:min(limit, len(rows))] {
		item := wallet.HistoryItem{Entry: r.Entry, EntryID: r.id}
		if cp, ok := s.st.accounts[r.Counterparty]; ok {
			item.CounterpartyAccount = &cp
		}
		items = append(items, item)
	}
	return items, nil
}

func older(r row, c wallet.Cursor) bool {
	if !r.CreatedAt.Equal(c.CreatedAt) {
		return r.CreatedAt.Before(c.CreatedAt)
	}
	return r.id < c.EntryID
}

func (s *Store) Seed(_ context.Context, accounts []wallet.Account) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range accounts {
		cur := s.st.accounts[a.ID]
		cur.ID, cur.Kind, cur.Name = a.ID, a.Kind, a.Name
		s.st.accounts[a.ID] = cur
	}
	return nil
}

type tx struct {
	st *state
}

func (t *tx) LockAccounts(_ context.Context, ids ...wallet.AccountID) (map[wallet.AccountID]wallet.Account, error) {
	out := make(map[wallet.AccountID]wallet.Account, len(ids))
	for _, id := range ids {
		if a, ok := t.st.accounts[id]; ok {
			out[id] = a
		}
	}
	return out, nil
}

func (t *tx) Idempotency(_ context.Context, user wallet.AccountID, key wallet.IdempotencyKey) (wallet.IdempotencyRecord, bool, error) {
	r, ok := t.st.records[recordKey{user, key}]
	return r, ok, nil
}

var (
	errUnknownAccount = errors.New("memstore: unknown account")
	errZeroAmount     = errors.New("memstore: zero amount")
	errNegative       = errors.New("memstore: balance would be negative")
	errDuplicateKey   = errors.New("memstore: duplicate idempotency key")
)

func (t *tx) Post(_ context.Context, e wallet.Entry) (wallet.Satang, error) {
	a, ok := t.st.accounts[e.Account]
	if !ok {
		return 0, fmt.Errorf("%w %q", errUnknownAccount, e.Account)
	}
	if e.Amount == 0 {
		return 0, errZeroAmount
	}
	if a.Balance+e.Amount < 0 {
		return 0, fmt.Errorf("%w for %q", errNegative, e.Account)
	}
	a.Balance += e.Amount
	t.st.accounts[e.Account] = a
	t.st.entries = append(t.st.entries, row{id: int64(len(t.st.entries)) + 1, Entry: e})
	return a.Balance, nil
}

func (t *tx) SaveIdempotency(_ context.Context, r wallet.IdempotencyRecord) error {
	k := recordKey{r.User, r.Key}
	if _, ok := t.st.records[k]; ok {
		return errDuplicateKey
	}
	t.st.records[k] = r
	return nil
}
