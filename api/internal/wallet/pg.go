package wallet

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// execute runs design.md section 5's steps 1 to 9. Every debit of a wallet
// happens while holding that wallet's row lock, and the balance is summed
// after the lock in its own statement, so READ COMMITTED sees the previous
// holder's commit.
func (s *Service) execute(ctx context.Context, c Command, fp [32]byte) (res Result, err error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return Result{}, fmt.Errorf("begin: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback(context.WithoutCancel(ctx))
		}
	}()

	var actorKind AccountKind
	err = tx.QueryRow(ctx, `SELECT kind FROM accounts WHERE id = $1 FOR NO KEY UPDATE`, c.Actor).Scan(&actorKind)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && actorKind == AccountSystem) {
		return Result{}, ErrUnauthenticated
	}
	if err != nil {
		return Result{}, fmt.Errorf("lock actor: %w", err)
	}

	var (
		prevID   string
		prevHash []byte
		prevBal  int64
	)
	err = tx.QueryRow(ctx,
		`SELECT id::text, request_hash, reply_balance FROM transactions WHERE actor_id = $1 AND idempotency_key = $2`,
		c.Actor, c.IdempotencyKey).Scan(&prevID, &prevHash, &prevBal)
	switch {
	case err == nil:
		if !bytes.Equal(prevHash, fp[:]) {
			return Result{}, ErrIdempotencyConflict
		}
		return Result{TransactionID: prevID, Balance: prevBal, Replayed: true}, tx.Rollback(ctx)
	case !errors.Is(err, pgx.ErrNoRows):
		return Result{}, fmt.Errorf("idempotency lookup: %w", err)
	}

	var cp *Account
	if c.Kind != KindTopup {
		if cp, err = accountIn(ctx, tx, c.Counterparty); err != nil {
			return Result{}, err
		}
	}

	var bal int64
	if err = tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount), 0) FROM ledger_entries WHERE account_id = $1`, c.Actor).Scan(&bal); err != nil {
		return Result{}, fmt.Errorf("actor balance: %w", err)
	}

	p, err := Plan(c, bal, cp)
	if err != nil {
		return Result{}, err
	}

	var id string
	err = tx.QueryRow(ctx, `
		INSERT INTO transactions (kind, actor_id, amount, idempotency_key, request_hash, reply_balance)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id::text`,
		c.Kind, c.Actor, p.Amount, c.IdempotencyKey, fp[:], p.ActorBalance).Scan(&id)
	if err != nil {
		return Result{}, fmt.Errorf("insert transaction: %w", err)
	}
	if _, err = tx.Exec(ctx, `
		INSERT INTO ledger_entries (transaction_id, account_id, amount)
		VALUES ($1, $2, -$4::bigint), ($1, $3, $4::bigint)`,
		id, p.Debit, p.Credit, p.Amount); err != nil {
		return Result{}, fmt.Errorf("insert entries: %w", err)
	}
	if s.faultAfterAppend != nil {
		if err = s.faultAfterAppend(); err != nil {
			return Result{}, err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return Result{}, fmt.Errorf("commit: %w", err)
	}
	return Result{TransactionID: id, Balance: p.ActorBalance}, nil
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// accountIn returns the account row, or nil when it does not exist.
func accountIn(ctx context.Context, q querier, id AccountID) (*Account, error) {
	var a Account
	err := q.QueryRow(ctx, `SELECT id, kind, display_name FROM accounts WHERE id = $1`, id).Scan(&a.ID, &a.Kind, &a.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("account %s: %w", id, err)
	}
	return &a, nil
}

func (s *Service) account(ctx context.Context, id AccountID) (*Account, error) {
	return accountIn(ctx, s.pool, id)
}

func (s *Service) balance(ctx context.Context, id AccountID) (int64, error) {
	var bal int64
	if err := s.pool.QueryRow(ctx, `SELECT COALESCE(SUM(amount), 0) FROM ledger_entries WHERE account_id = $1`, id).Scan(&bal); err != nil {
		return 0, fmt.Errorf("balance %s: %w", id, err)
	}
	return bal, nil
}

func (s *Service) history(ctx context.Context, viewer AccountID, limit int) ([]HistoryItem, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT t.id::text, t.kind, e.amount, t.created_at, o.account_id, a.kind, a.display_name
		FROM ledger_entries e
		JOIN transactions t ON t.id = e.transaction_id
		JOIN ledger_entries o ON o.transaction_id = e.transaction_id AND o.account_id <> e.account_id
		JOIN accounts a ON a.id = o.account_id
		WHERE e.account_id = $1
		ORDER BY e.id DESC
		LIMIT $2`, viewer, limit)
	if err != nil {
		return nil, fmt.Errorf("history: %w", err)
	}
	items := []HistoryItem{}
	for rows.Next() {
		var (
			it   HistoryItem
			kind Kind
			cp   Account
		)
		if err := rows.Scan(&it.ID, &kind, &it.Amount, &it.CreatedAt, &cp.ID, &cp.Kind, &cp.Name); err != nil {
			return nil, fmt.Errorf("history row: %w", err)
		}
		it.Type = historyType(kind, it.Amount)
		if kind != KindTopup {
			it.Counterparty = &cp
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("history: %w", err)
	}
	return items, nil
}

func (s *Service) accounts(ctx context.Context) ([]Account, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, kind, display_name FROM accounts
		WHERE kind <> 'system'
		ORDER BY array_position(ARRAY['user','merchant','biller'], kind), id`)
	if err != nil {
		return nil, fmt.Errorf("accounts: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Account, error) {
		var a Account
		err := r.Scan(&a.ID, &a.Kind, &a.Name)
		return a, err
	})
	if err != nil {
		return nil, fmt.Errorf("accounts: %w", err)
	}
	return list, nil
}
