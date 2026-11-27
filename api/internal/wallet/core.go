// Package wallet is the money core. Every rule in docs/brief.md is decided
// here, in Go: handlers only parse transport, and SQL only locks, reads and
// appends. Amounts are integer satang. Simulated funds only.
package wallet

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"regexp"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// MaxAmount caps one command at ฿1,000,000 so every SUM stays far from int64 overflow.
const MaxAmount int64 = 100_000_000

// Currency is the only currency a wallet holds.
const Currency = "THB"

// TopupSource is the system account that funds simulated top-ups.
const TopupSource AccountID = "sys-topup"

type AccountID string

// Kind is the kind of money movement.
type Kind string

const (
	KindTopup    Kind = "topup"
	KindTransfer Kind = "transfer"
	KindPayment  Kind = "payment"
)

type AccountKind string

const (
	AccountUser     AccountKind = "user"
	AccountMerchant AccountKind = "merchant"
	AccountBiller   AccountKind = "biller"
	AccountSystem   AccountKind = "system"
)

// Code is one of the brief's error codes.
type Code string

const (
	CodeInvalidRequest      Code = "invalid_request"
	CodeInvalidAmount       Code = "invalid_amount"
	CodeMissingKey          Code = "missing_idempotency_key"
	CodeUnauthenticated     Code = "unauthenticated"
	CodeNotFound            Code = "not_found"
	CodeIdempotencyConflict Code = "idempotency_conflict"
	CodeInsufficientFunds   Code = "insufficient_funds"
	CodeSelfTransfer        Code = "self_transfer"
)

// Error is a rule violation the caller can act on. Any other error is a bug
// or an outage.
type Error struct{ Code Code }

func (e *Error) Error() string { return string(e.Code) }

var (
	ErrInvalidRequest      = &Error{CodeInvalidRequest}
	ErrInvalidAmount       = &Error{CodeInvalidAmount}
	ErrMissingKey          = &Error{CodeMissingKey}
	ErrUnauthenticated     = &Error{CodeUnauthenticated}
	ErrNotFound            = &Error{CodeNotFound}
	ErrIdempotencyConflict = &Error{CodeIdempotencyConflict}
	ErrInsufficientFunds   = &Error{CodeInsufficientFunds}
	ErrSelfTransfer        = &Error{CodeSelfTransfer}
)

type Account struct {
	ID   AccountID
	Kind AccountKind
	Name string
}

// Command is one money-moving request. It has no "from" field: the debited
// account is always the actor, or TopupSource for a top-up, so a caller can
// only debit its own wallet.
type Command struct {
	Actor          AccountID
	IdempotencyKey string
	Kind           Kind
	Counterparty   AccountID // empty for a top-up
	Amount         int64     // satang, already parsed
}

// Result is the frozen reply of a command. A replay returns the original.
type Result struct {
	TransactionID string
	Balance       int64 // the actor's balance right after the movement
	Replayed      bool
}

// Posting is the planned movement: Amount moves from Debit to Credit, and the
// actor ends at ActorBalance.
type Posting struct {
	Debit        AccountID
	Credit       AccountID
	Amount       int64
	ActorBalance int64
}

type Wallet struct {
	Account
	Balance  int64
	Currency string
}

type HistoryType string

const (
	HistoryTopup       HistoryType = "topup"
	HistoryTransferIn  HistoryType = "transfer_in"
	HistoryTransferOut HistoryType = "transfer_out"
	HistoryPayment     HistoryType = "payment"
)

// HistoryItem is one movement as the viewer sees it. Amount is signed:
// positive for money in. Counterparty is nil for a top-up.
type HistoryItem struct {
	ID           string
	Type         HistoryType
	Amount       int64
	Counterparty *Account
	CreatedAt    time.Time
}

const MaxHistoryLimit = 100

var digits = regexp.MustCompile(`^[0-9]+$`)

// ParseAmount accepts only a bare JSON integer literal in 1..MaxAmount.
func ParseAmount(raw json.RawMessage) (int64, error) {
	if !digits.Match(raw) {
		return 0, ErrInvalidAmount
	}
	n, err := strconv.ParseInt(string(raw), 10, 64)
	if err != nil || n < 1 || n > MaxAmount {
		return 0, ErrInvalidAmount
	}
	return n, nil
}

// ValidateIdempotencyKey accepts 1..255 printable ASCII characters.
func ValidateIdempotencyKey(key string) error {
	if key == "" {
		return ErrMissingKey
	}
	if len(key) > 255 {
		return ErrInvalidRequest
	}
	for i := range len(key) {
		if key[i] < 0x20 || key[i] > 0x7e {
			return ErrInvalidRequest
		}
	}
	return nil
}

// Fingerprint identifies a command's payload. Actor and key are not part of
// it: they are the idempotency scope, not the payload.
func Fingerprint(c Command) [32]byte {
	return sha256.Sum256([]byte("v1|" + string(c.Kind) + "|" + string(c.Counterparty) + "|" + strconv.FormatInt(c.Amount, 10)))
}

// validate checks what needs no database, in the design's error precedence.
func validate(c Command) error {
	if err := ValidateIdempotencyKey(c.IdempotencyKey); err != nil {
		return err
	}
	switch c.Kind {
	case KindTopup:
		if c.Counterparty != "" {
			return ErrInvalidRequest
		}
	case KindTransfer, KindPayment:
		if c.Counterparty == "" {
			return ErrInvalidRequest
		}
	default:
		return ErrInvalidRequest
	}
	if c.Amount < 1 || c.Amount > MaxAmount {
		return ErrInvalidAmount
	}
	if c.Counterparty != "" && c.Counterparty == c.Actor {
		return ErrSelfTransfer
	}
	return nil
}

// payeeKinds lists which counterparty kinds each command may credit.
var payeeKinds = map[Kind]map[AccountKind]bool{
	KindTransfer: {AccountUser: true},
	KindPayment:  {AccountMerchant: true, AccountBiller: true},
}

// Plan decides a command against the actor's current balance and the
// counterparty's row (nil when it does not exist). It is pure.
func Plan(c Command, actorBalance int64, cp *Account) (Posting, error) {
	if err := validate(c); err != nil {
		return Posting{}, err
	}
	if c.Kind == KindTopup {
		return Posting{Debit: TopupSource, Credit: c.Actor, Amount: c.Amount, ActorBalance: actorBalance + c.Amount}, nil
	}
	if cp == nil || cp.ID != c.Counterparty || !payeeKinds[c.Kind][cp.Kind] {
		return Posting{}, ErrNotFound
	}
	if actorBalance < c.Amount {
		return Posting{}, ErrInsufficientFunds
	}
	return Posting{Debit: c.Actor, Credit: cp.ID, Amount: c.Amount, ActorBalance: actorBalance - c.Amount}, nil
}

// historyType maps a stored movement to the viewer's type, from the sign of
// the viewer's own entry.
func historyType(k Kind, amount int64) HistoryType {
	switch {
	case k == KindTopup:
		return HistoryTopup
	case k == KindPayment:
		return HistoryPayment
	case amount < 0:
		return HistoryTransferOut
	default:
		return HistoryTransferIn
	}
}

// Service runs commands and reads against PostgreSQL.
type Service struct {
	pool             *pgxpool.Pool
	faultAfterAppend func() error // test hook, see export_test.go
}

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Authenticate resolves a raw X-User-ID. Every seeded account except the
// system source may act.
func (s *Service) Authenticate(ctx context.Context, rawID string) (AccountID, error) {
	if rawID == "" {
		return "", ErrUnauthenticated
	}
	a, err := s.account(ctx, AccountID(rawID))
	if err != nil {
		return "", err
	}
	if a == nil || a.Kind == AccountSystem {
		return "", ErrUnauthenticated
	}
	return a.ID, nil
}

// Execute runs a money-moving command once per (actor, idempotency key).
// The caller authenticates the actor first (Authenticate), so a 401 wins
// over every request error. An actor that cannot act still gets
// ErrUnauthenticated here, after the request checks.
func (s *Service) Execute(ctx context.Context, c Command) (Result, error) {
	if err := validate(c); err != nil {
		return Result{}, err
	}
	return s.execute(ctx, c, Fingerprint(c))
}

// Wallet returns an account with its balance, recomputed from the ledger.
func (s *Service) Wallet(ctx context.Context, id AccountID) (Wallet, error) {
	a, err := s.account(ctx, id)
	if err != nil {
		return Wallet{}, err
	}
	if a == nil {
		return Wallet{}, ErrNotFound
	}
	bal, err := s.balance(ctx, id)
	if err != nil {
		return Wallet{}, err
	}
	return Wallet{Account: *a, Balance: bal, Currency: Currency}, nil
}

// History returns the viewer's newest movements first, at most limit of them.
func (s *Service) History(ctx context.Context, viewer AccountID, limit int) ([]HistoryItem, error) {
	if limit < 1 || limit > MaxHistoryLimit {
		return nil, ErrInvalidRequest
	}
	return s.history(ctx, viewer, limit)
}

// Accounts lists every account a user can act as or pay, without the system source.
func (s *Service) Accounts(ctx context.Context) ([]Account, error) {
	return s.accounts(ctx)
}
