// Package pgstore is the PostgreSQL adapter of the wallet store port. Its SQL
// locks, reads and writes exactly what the core asks; every money rule lives
// in package wallet.
package pgstore

import (
	"context"
	"errors"
	"net"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/athapong/campus-wallet-demo/internal/wallet"
)

// DSN builds the connection URL from POSTGRES_USER, POSTGRES_PASSWORD,
// POSTGRES_DB, DB_HOST (default localhost) and DB_PORT (default 5432).
func DSN(getenv func(string) string) string {
	or := func(key, def string) string {
		if v := getenv(key); v != "" {
			return v
		}
		return def
	}
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(getenv("POSTGRES_USER"), getenv("POSTGRES_PASSWORD")),
		Host:     net.JoinHostPort(or("DB_HOST", "localhost"), or("DB_PORT", "5432")),
		Path:     "/" + getenv("POSTGRES_DB"),
		RawQuery: "sslmode=disable",
	}
	return u.String()
}

type Store struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// InTx runs fn at READ COMMITTED, which lets a request waiting on a row lock
// see the idempotency record its predecessor committed.
func (s *Store) InTx(ctx context.Context, fn func(wallet.Tx) error) error {
	return pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		return fn(txn{tx})
	})
}

func scanAccount(row pgx.CollectableRow) (wallet.Account, error) {
	var a wallet.Account
	return a, row.Scan(&a.ID, &a.Kind, &a.Name, &a.Balance)
}

func (s *Store) Account(ctx context.Context, id wallet.AccountID) (wallet.Account, bool, error) {
	rows, _ := s.pool.Query(ctx, "SELECT id, kind, display_name, balance FROM accounts WHERE id = $1", string(id))
	a, err := pgx.CollectExactlyOneRow(rows, scanAccount)
	if errors.Is(err, pgx.ErrNoRows) {
		return wallet.Account{}, false, nil
	}
	return a, err == nil, err
}

func (s *Store) Accounts(ctx context.Context) ([]wallet.Account, error) {
	rows, _ := s.pool.Query(ctx, "SELECT id, kind, display_name, balance FROM accounts ORDER BY id")
	return pgx.CollectRows(rows, scanAccount)
}

func (s *Store) History(ctx context.Context, id wallet.AccountID, limit int, before *wallet.Cursor) ([]wallet.HistoryItem, error) {
	var at *time.Time
	var entryID int64
	if before != nil {
		at, entryID = &before.CreatedAt, before.EntryID
	}
	rows, _ := s.pool.Query(ctx, `
		SELECT e.id, e.transaction_id::text, e.account_id, e.type, e.amount, e.created_at,
		       c.id, c.kind, c.display_name, c.balance
		FROM ledger_entries e
		LEFT JOIN accounts c ON c.id = e.counterparty_id
		WHERE e.account_id = $1 AND ($2::timestamptz IS NULL OR (e.created_at, e.id) < ($2, $3))
		ORDER BY e.created_at DESC, e.id DESC
		LIMIT $4`, string(id), at, entryID, limit)
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (wallet.HistoryItem, error) {
		var it wallet.HistoryItem
		var cpID, cpKind, cpName *string
		var cpBalance *int64
		err := row.Scan(&it.EntryID, &it.TransactionID, &it.Account, &it.Type, &it.Amount, &it.CreatedAt,
			&cpID, &cpKind, &cpName, &cpBalance)
		it.CreatedAt = it.CreatedAt.UTC()
		if cpID != nil {
			it.Counterparty = wallet.AccountID(*cpID)
			it.CounterpartyAccount = &wallet.Account{
				ID: wallet.AccountID(*cpID), Kind: wallet.AccountKind(*cpKind),
				Name: *cpName, Balance: wallet.Satang(*cpBalance),
			}
		}
		return it, err
	})
}

// Seed upserts kind and display name and never touches balance.
func (s *Store) Seed(ctx context.Context, accounts []wallet.Account) error {
	ids := make([]string, len(accounts))
	kinds := make([]string, len(accounts))
	names := make([]string, len(accounts))
	for i, a := range accounts {
		ids[i], kinds[i], names[i] = string(a.ID), string(a.Kind), a.Name
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO accounts (id, kind, display_name)
		SELECT * FROM unnest($1::text[], $2::text[], $3::text[])
		ON CONFLICT (id) DO UPDATE SET kind = excluded.kind, display_name = excluded.display_name`,
		ids, kinds, names)
	return err
}

type txn struct {
	tx pgx.Tx
}

// LockAccounts takes FOR NO KEY UPDATE, which does not conflict with the
// KEY SHARE lock a foreign key check takes on the same row.
func (t txn) LockAccounts(ctx context.Context, ids ...wallet.AccountID) (map[wallet.AccountID]wallet.Account, error) {
	keys := make([]string, len(ids))
	for i, id := range ids {
		keys[i] = string(id)
	}
	rows, _ := t.tx.Query(ctx, `
		SELECT id, kind, display_name, balance FROM accounts
		WHERE id = ANY($1) ORDER BY id FOR NO KEY UPDATE`, keys)
	accounts, err := pgx.CollectRows(rows, scanAccount)
	if err != nil {
		return nil, err
	}
	out := make(map[wallet.AccountID]wallet.Account, len(accounts))
	for _, a := range accounts {
		out[a.ID] = a
	}
	return out, nil
}

func (t txn) Idempotency(ctx context.Context, user wallet.AccountID, key wallet.IdempotencyKey) (wallet.IdempotencyRecord, bool, error) {
	r := wallet.IdempotencyRecord{User: user, Key: key}
	err := t.tx.QueryRow(ctx, `
		SELECT operation, coalesce(counterparty_id, ''), amount, transaction_id::text, balance, created_at
		FROM idempotency_records WHERE user_id = $1 AND key = $2`, string(user), string(key)).
		Scan(&r.Operation, &r.Counterparty, &r.Amount, &r.TransactionID, &r.Balance, &r.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return wallet.IdempotencyRecord{}, false, nil
	}
	r.CreatedAt = r.CreatedAt.UTC()
	return r, err == nil, err
}

// Post appends the entry and moves the balance in one statement.
func (t txn) Post(ctx context.Context, e wallet.Entry) (wallet.Satang, error) {
	var balance wallet.Satang
	err := t.tx.QueryRow(ctx, `
		WITH e AS (
			INSERT INTO ledger_entries (transaction_id, account_id, type, amount, counterparty_id, created_at)
			VALUES ($1, $2, $3, $4, nullif($5, ''), $6)
			RETURNING account_id, amount
		)
		UPDATE accounts a SET balance = a.balance + e.amount FROM e WHERE a.id = e.account_id
		RETURNING a.balance`,
		e.TransactionID, string(e.Account), string(e.Type), int64(e.Amount), string(e.Counterparty), e.CreatedAt).
		Scan(&balance)
	return balance, err
}

func (t txn) SaveIdempotency(ctx context.Context, r wallet.IdempotencyRecord) error {
	_, err := t.tx.Exec(ctx, `
		INSERT INTO idempotency_records (user_id, key, operation, counterparty_id, amount, transaction_id, balance, created_at)
		VALUES ($1, $2, $3, nullif($4, ''), $5, $6, $7, $8)`,
		string(r.User), string(r.Key), string(r.Operation), string(r.Counterparty), int64(r.Amount),
		r.TransactionID, int64(r.Balance), r.CreatedAt)
	return err
}
