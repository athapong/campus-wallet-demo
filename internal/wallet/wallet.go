// Package wallet is the money core. It owns every money rule and defines the
// store port that the adapters implement.
package wallet

import "time"

type (
	AccountID      string
	IdempotencyKey string
	Satang         int64
	AccountKind    string
	Operation      string
	EntryType      string
)

// MaxAmount is 1,000,000 baht per request, which keeps every sum far from int64 overflow.
const MaxAmount Satang = 100_000_000

// MaxHistoryLimit is the largest page History returns.
const MaxHistoryLimit = 100

const (
	KindUser     AccountKind = "user"
	KindMerchant AccountKind = "merchant"
	KindBiller   AccountKind = "biller"
)

const (
	OpTopUp    Operation = "topup"
	OpTransfer Operation = "transfer"
	OpPayment  Operation = "payment"
)

const (
	EntryTopUp       EntryType = "topup"
	EntryTransferIn  EntryType = "transfer_in"
	EntryTransferOut EntryType = "transfer_out"
	EntryPayment     EntryType = "payment"
)

type Account struct {
	ID      AccountID
	Kind    AccountKind
	Name    string
	Balance Satang
}

// Entry is one ledger leg. Amount is signed: positive for money in, negative
// for money out. Counterparty is empty for a top up.
type Entry struct {
	TransactionID string
	Account       AccountID
	Type          EntryType
	Amount        Satang
	Counterparty  AccountID
	CreatedAt     time.Time
}

// IdempotencyRecord holds the request fingerprint (Operation, Counterparty,
// Amount) and the stored result (TransactionID, Balance) of one success.
type IdempotencyRecord struct {
	User          AccountID
	Key           IdempotencyKey
	CreatedAt     time.Time
	Operation     Operation
	Counterparty  AccountID
	Amount        Satang
	TransactionID string
	Balance       Satang
}

type Receipt struct {
	TransactionID string
	Balance       Satang
	Replayed      bool
}

// HistoryItem is one ledger entry of the reader. CounterpartyAccount is nil for a top up.
type HistoryItem struct {
	Entry
	EntryID             int64
	CounterpartyAccount *Account
}

// Cursor marks the last item of a page. The next page starts strictly older.
type Cursor struct {
	CreatedAt time.Time
	EntryID   int64
}

// Commands have no source-account field. The payer is always User, so
// "debit only your own wallet" cannot be expressed wrongly.
type (
	TopUp struct {
		User   AccountID
		Key    IdempotencyKey
		Amount Satang
	}
	Transfer struct {
		User   AccountID
		Key    IdempotencyKey
		To     AccountID
		Amount Satang
	}
	Pay struct {
		User   AccountID
		Key    IdempotencyKey
		Payee  AccountID
		Amount Satang
	}
)

// Error values are the API error codes.
type Error string

func (e Error) Error() string { return string(e) }

const (
	ErrInvalidRequest        Error = "invalid_request"
	ErrInvalidAmount         Error = "invalid_amount"
	ErrMissingIdempotencyKey Error = "missing_idempotency_key"
	ErrUnauthenticated       Error = "unauthenticated"
	ErrNotFound              Error = "not_found"
	ErrIdempotencyConflict   Error = "idempotency_conflict"
	ErrInsufficientFunds     Error = "insufficient_funds"
	ErrSelfTransfer          Error = "self_transfer"
)

// SeedAccounts are the synthetic accounts of the brief. Every wallet starts at 0.
var SeedAccounts = []Account{
	{ID: "stu-001", Kind: KindUser, Name: "Demo Student A"},
	{ID: "stu-002", Kind: KindUser, Name: "Demo Student B"},
	{ID: "stu-003", Kind: KindUser, Name: "Demo Student C"},
	{ID: "mer-canteen", Kind: KindMerchant, Name: "โรงอาหารกลาง (demo)"},
	{ID: "mer-bookstore", Kind: KindMerchant, Name: "ร้านหนังสือ (demo)"},
	{ID: "bill-water", Kind: KindBiller, Name: "ค่าน้ำ (demo)"},
	{ID: "bill-electric", Kind: KindBiller, Name: "ค่าไฟ (demo)"},
}
