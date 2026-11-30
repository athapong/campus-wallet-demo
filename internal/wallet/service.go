package wallet

import (
	"context"
	"errors"
	"slices"
	"time"
)

var errNotImplemented = errors.New("not implemented")

type Service struct {
	store Store
	now   func() time.Time
	newID func() string
}

func New(store Store, now func() time.Time, newID func() string) *Service {
	return &Service{store: store, now: now, newID: newID}
}

func (s *Service) Authenticate(ctx context.Context, id AccountID) (Account, error) {
	return Account{}, errNotImplemented
}

func (s *Service) TopUp(ctx context.Context, c TopUp) (Receipt, error) {
	return s.execute(ctx, command{op: OpTopUp, user: c.User, key: c.Key, amount: c.Amount})
}

func (s *Service) Transfer(ctx context.Context, c Transfer) (Receipt, error) {
	return s.execute(ctx, command{op: OpTransfer, user: c.User, key: c.Key, counterparty: c.To, amount: c.Amount})
}

func (s *Service) Pay(ctx context.Context, c Pay) (Receipt, error) {
	return s.execute(ctx, command{op: OpPayment, user: c.User, key: c.Key, counterparty: c.Payee, amount: c.Amount})
}

func (s *Service) History(ctx context.Context, user AccountID, limit int, before *Cursor) ([]HistoryItem, *Cursor, error) {
	return nil, nil, errNotImplemented
}

func (s *Service) Directory(ctx context.Context, user AccountID) ([]Account, error) {
	return nil, errNotImplemented
}

type command struct {
	op           Operation
	user         AccountID
	key          IdempotencyKey
	counterparty AccountID // empty for a top up
	amount       Satang
}

// specs holds what differs between the two-leg operations. A top up has one
// credit leg and no counterparty.
var specs = map[Operation]struct {
	payees  []AccountKind
	out, in EntryType
}{
	OpTransfer: {[]AccountKind{KindUser}, EntryTransferOut, EntryTransferIn},
	OpPayment:  {[]AccountKind{KindMerchant, KindBiller}, EntryPayment, EntryPayment},
}

func (s *Service) execute(ctx context.Context, c command) (Receipt, error) {
	ids := []AccountID{c.user}
	if c.counterparty != "" && c.counterparty != c.user {
		ids = append(ids, c.counterparty)
	}
	var receipt Receipt
	err := s.store.InTx(ctx, func(tx Tx) error {
		locked, err := tx.LockAccounts(ctx, ids...)
		if err != nil {
			return err
		}
		if payer, ok := locked[c.user]; !ok || payer.Kind != KindUser {
			return ErrUnauthenticated
		}
		// The key is checked before every payload rule, so any reuse with
		// another payload is a conflict, whatever else is wrong with it.
		rec, found, err := tx.Idempotency(ctx, c.user, c.key)
		if err != nil {
			return err
		}
		if found {
			if rec.Operation != c.op || rec.Counterparty != c.counterparty || rec.Amount != c.amount {
				return ErrIdempotencyConflict
			}
			receipt = Receipt{TransactionID: rec.TransactionID, Balance: rec.Balance, Replayed: true}
			return nil
		}
		entries, err := plan(c, locked, s.newID(), s.now().UTC().Truncate(time.Microsecond))
		if err != nil {
			return err
		}
		var balance Satang
		for _, e := range entries {
			b, err := tx.Post(ctx, e)
			if err != nil {
				return err
			}
			if e.Account == c.user {
				balance = b
			}
		}
		receipt = Receipt{TransactionID: entries[0].TransactionID, Balance: balance}
		return tx.SaveIdempotency(ctx, IdempotencyRecord{
			User: c.user, Key: c.key, CreatedAt: entries[0].CreatedAt,
			Operation: c.op, Counterparty: c.counterparty, Amount: c.amount,
			TransactionID: receipt.TransactionID, Balance: balance,
		})
	})
	if err != nil {
		return Receipt{}, err
	}
	return receipt, nil
}

// plan applies the payload rules to the locked accounts and returns the
// entries of transaction id at time at, the debit first. It is pure.
func plan(c command, locked map[AccountID]Account, id string, at time.Time) ([]Entry, error) {
	if c.amount <= 0 || c.amount > MaxAmount {
		return nil, ErrInvalidAmount
	}
	if c.op == OpTopUp {
		return []Entry{{TransactionID: id, Account: c.user, Type: EntryTopUp, Amount: c.amount, CreatedAt: at}}, nil
	}
	if c.counterparty == c.user {
		return nil, ErrSelfTransfer
	}
	spec := specs[c.op]
	payee, ok := locked[c.counterparty]
	if !ok || !slices.Contains(spec.payees, payee.Kind) {
		return nil, ErrNotFound
	}
	if locked[c.user].Balance < c.amount {
		return nil, ErrInsufficientFunds
	}
	return []Entry{
		{TransactionID: id, Account: c.user, Type: spec.out, Amount: -c.amount, Counterparty: c.counterparty, CreatedAt: at},
		{TransactionID: id, Account: c.counterparty, Type: spec.in, Amount: c.amount, Counterparty: c.user, CreatedAt: at},
	}, nil
}
