package wallet

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type Service struct {
	store Store
	now   func() time.Time
	newID func() string
}

func New(store Store, now func() time.Time, newID func() string) *Service {
	return &Service{store: store, now: now, newID: newID}
}

// Authenticate returns the student behind id. Merchants and billers cannot sign in.
func (s *Service) Authenticate(ctx context.Context, id AccountID) (Account, error) {
	if !validID(id) {
		return Account{}, ErrUnauthenticated
	}
	a, ok, err := s.store.Account(ctx, id)
	if err != nil {
		return Account{}, err
	}
	if !ok || a.Kind != KindUser {
		return Account{}, ErrUnauthenticated
	}
	return a, nil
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

// History returns up to limit items of the student user older than before,
// newest first, and the cursor of the next page, which is nil on the last page.
func (s *Service) History(ctx context.Context, user AccountID, limit int, before *Cursor) ([]HistoryItem, *Cursor, error) {
	if _, err := s.Authenticate(ctx, user); err != nil {
		return nil, nil, err
	}
	if limit < 1 || limit > MaxHistoryLimit {
		return nil, nil, ErrInvalidRequest
	}
	items, err := s.store.History(ctx, user, limit+1, before)
	if err != nil {
		return nil, nil, err
	}
	if len(items) <= limit {
		return items, nil, nil
	}
	items = items[:limit]
	last := items[limit-1]
	return items, &Cursor{CreatedAt: last.CreatedAt, EntryID: last.EntryID}, nil
}

// Directory returns every account except the student user.
func (s *Service) Directory(ctx context.Context, user AccountID) ([]Account, error) {
	if _, err := s.Authenticate(ctx, user); err != nil {
		return nil, err
	}
	all, err := s.store.Accounts(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(a Account) bool { return a.ID == user }), nil
}

var idPattern = regexp.MustCompile(`^[a-z0-9-]{1,64}$`)

// validID reports whether id has the shape of an account id. No id of another
// shape exists, so it never needs to reach the store.
func validID(id AccountID) bool { return idPattern.MatchString(string(id)) }

func checkKey(k IdempotencyKey) error {
	if k == "" {
		return ErrMissingIdempotencyKey
	}
	if len(k) > 255 || !utf8.ValidString(string(k)) || strings.ContainsFunc(string(k), unicode.IsControl) {
		return ErrInvalidRequest
	}
	return nil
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
	if !validID(c.user) {
		return Receipt{}, ErrUnauthenticated
	}
	if err := checkKey(c.key); err != nil {
		return Receipt{}, err
	}
	// A counterparty of another shape cannot exist, so it is not locked and
	// plan later rejects it as not found.
	ids := []AccountID{c.user}
	if validID(c.counterparty) && c.counterparty != c.user {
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
		id, at := s.newID(), s.now().UTC().Truncate(time.Microsecond)
		entries, err := plan(c, locked, id, at)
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
		receipt = Receipt{TransactionID: id, Balance: balance}
		return tx.SaveIdempotency(ctx, IdempotencyRecord{
			User: c.user, Key: c.key, CreatedAt: at,
			Operation: c.op, Counterparty: c.counterparty, Amount: c.amount,
			TransactionID: id, Balance: balance,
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
