package wallet

import "context"

// Store is the core's output port.
type Store interface {
	// InTx commits if fn returns nil, else rolls back every write fn made.
	InTx(ctx context.Context, fn func(Tx) error) error
	Account(ctx context.Context, id AccountID) (Account, bool, error)
	// Accounts returns every account ordered by id.
	Accounts(ctx context.Context) ([]Account, error)
	// History returns up to limit items of id older than before (nil means
	// from the newest), newest first by CreatedAt then EntryID.
	History(ctx context.Context, id AccountID, limit int, before *Cursor) ([]HistoryItem, error)
	// Seed upserts kind and name of each account and never changes a balance.
	Seed(ctx context.Context, accounts []Account) error
}

// Tx holds every write. Writes exist only inside InTx.
type Tx interface {
	// LockAccounts locks the existing accounts among ids in ascending id
	// order and returns them. Unknown ids are left out of the map.
	LockAccounts(ctx context.Context, ids ...AccountID) (map[AccountID]Account, error)
	Idempotency(ctx context.Context, user AccountID, key IdempotencyKey) (IdempotencyRecord, bool, error)
	// Post appends e and adds e.Amount to the account balance in one step and
	// returns the new balance. It is the only way to change a balance.
	Post(ctx context.Context, e Entry) (Satang, error)
	SaveIdempotency(ctx context.Context, r IdempotencyRecord) error
}
