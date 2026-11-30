# Campus Wallet design (round r3)

This document settles the shape of every layer before any code is written. `docs/brief.md` is the source of truth for scope and the API contract. `docs/backlog.md` records the scope the operator picked, Option A, the full brief MVP. `docs/plan.md` splits this design into PRs.

Funds are simulated. Money is integer satang in Go (`int64`), SQL (`bigint`) and the web app (`number`, always an integer). Baht appear only at display time.

## 1. Repository layout

```text
go.mod                         module github.com/athapong/campus-wallet-demo
.golangci.yml                  golangci-lint v2 config
cmd/api/main.go                wiring only: config, pgx pool, migrate, seed, HTTP server
internal/wallet/               the core: types, errors, the store port, Service
internal/wallet/memstore/      in-memory fake of the port
internal/wallet/pgstore/       PostgreSQL adapter, embedded migrations, seeding
internal/wallet/storetest/     shared rule suite and test helpers, run against both adapters
internal/httpapi/              handlers, X-User-ID middleware, error mapping
web/                           Vite, React, TypeScript app
Dockerfile.api                 multi-stage Go build
web/Dockerfile, web/nginx.conf static build served by nginx, /api proxied to the API
docker-compose.yml             db, api, web
scripts/stack.sh               start or stop a named local stack on chosen host ports
scripts/test-pg.sh             start a throwaway PostgreSQL, run the Go tests against it, remove it
scripts/smoke.sh               smoke test a running stack
.github/workflows/ci-go.yml    pull_request, ubuntu-latest
.github/workflows/ci-web.yml   pull_request, ubuntu-latest
.github/workflows/ci-stack.yml pull_request, ubuntu-latest, builds and smoke tests the Compose stack
.github/workflows/deploy.yml   push to main and workflow_dispatch, self-hosted runner
```

## 2. Data model

Three tables. Each account has exactly one THB wallet, so the wallet is the `balance` column on its account. `balance` is a cache of the ledger that the core updates in the same transaction and the same SQL statement as each entry.

```sql
CREATE TABLE accounts (
  id           text   PRIMARY KEY,
  kind         text   NOT NULL CHECK (kind IN ('user', 'merchant', 'biller')),
  display_name text   NOT NULL,
  balance      bigint NOT NULL DEFAULT 0 CHECK (balance >= 0)
);

CREATE TABLE ledger_entries (
  id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  transaction_id  uuid        NOT NULL,
  account_id      text        NOT NULL REFERENCES accounts (id),
  type            text        NOT NULL CHECK (type IN ('topup', 'transfer_in', 'transfer_out', 'payment')),
  amount          bigint      NOT NULL CHECK (amount <> 0),
  counterparty_id text        REFERENCES accounts (id),
  created_at      timestamptz NOT NULL,
  UNIQUE (transaction_id, account_id),
  CHECK (type <> 'topup' OR amount > 0),
  CHECK (type <> 'transfer_in' OR amount > 0),
  CHECK (type <> 'transfer_out' OR amount < 0),
  CHECK ((type = 'topup') = (counterparty_id IS NULL))
);
CREATE INDEX ledger_entries_history ON ledger_entries (account_id, created_at DESC, id DESC);

CREATE TABLE idempotency_records (
  user_id         text        NOT NULL REFERENCES accounts (id),
  key             text        NOT NULL CHECK (length(key) BETWEEN 1 AND 255),
  operation       text        NOT NULL CHECK (operation IN ('topup', 'transfer', 'payment')),
  counterparty_id text        REFERENCES accounts (id),
  amount          bigint      NOT NULL CHECK (amount > 0),
  transaction_id  uuid        NOT NULL,
  balance         bigint      NOT NULL CHECK (balance >= 0),
  created_at      timestamptz NOT NULL,
  PRIMARY KEY (user_id, key)
);
```

- `amount` in `ledger_entries` is signed: positive for money in, negative for money out. A transfer or payment writes two entries that share one `transaction_id` and sum to 0. A top up writes one entry with no counterparty.
- `ledger_entries.type` is the API's `type` value, so history maps columns to fields with no translation. A history item's `id` is its `transaction_id`, which matches the `transaction_id` in the `201` body.
- The idempotency fingerprint is the typed request `(operation, counterparty_id, amount)`, not a hash of the body. JSON whitespace or key order never causes a false conflict.
- The stored result is `(transaction_id, balance)`. Only a success writes a record. Every failure rolls back, so it stores nothing, as rule 1 requires. A retry with the same key after a failure runs again.
- `CHECK (balance >= 0)` is a backstop. The core checks funds first, so the constraint only fires if the core is wrong.

**Seeding.** The seed list lives once in the core as `wallet.SeedAccounts`, the seven accounts in the brief's Identity table. Both adapters apply it on startup with an upsert that sets `kind` and `display_name` and never touches `balance`, so a restart never resets money. New rows start at the default balance of 0.

**Migrations.** `pgstore` embeds `migrations/NNN_*.sql`. On startup it applies the files not yet in `schema_migrations(version)` inside one transaction that holds `pg_advisory_xact_lock`, so two API processes cannot race.

## 3. Go core (`internal/wallet`)

```go
type AccountID string
type IdempotencyKey string
type Satang int64

const MaxAmount Satang = 100_000_000 // 1,000,000 baht per request; keeps every sum far from int64 overflow

type AccountKind string // "user" | "merchant" | "biller"
type Operation string   // "topup" | "transfer" | "payment"
type EntryType string   // "topup" | "transfer_in" | "transfer_out" | "payment"

type Account struct { ID AccountID; Kind AccountKind; Name string; Balance Satang }
type Entry struct {
	TransactionID string; Account AccountID; Type EntryType
	Amount Satang; Counterparty AccountID; CreatedAt time.Time // Amount signed; Counterparty "" for topup
}
type IdempotencyRecord struct {
	User AccountID; Key IdempotencyKey; CreatedAt time.Time
	Operation Operation; Counterparty AccountID; Amount Satang // fingerprint
	TransactionID string; Balance Satang                       // stored result
}
type Receipt struct { TransactionID string; Balance Satang; Replayed bool }
type HistoryItem struct { Entry; EntryID int64; CounterpartyAccount *Account } // nil for topup
type Cursor struct { CreatedAt time.Time; EntryID int64 } // the last item of a page; the next page starts strictly older

// Commands have no source-account field. The payer is always User, the caller
// from X-User-ID, so "debit only your own wallet" cannot be expressed wrongly.
type TopUp    struct { User AccountID; Key IdempotencyKey; Amount Satang }
type Transfer struct { User AccountID; Key IdempotencyKey; To AccountID; Amount Satang }
type Pay      struct { User AccountID; Key IdempotencyKey; Payee AccountID; Amount Satang }

func New(store Store, now func() time.Time, newID func() string) *Service
func (s *Service) Authenticate(ctx context.Context, id AccountID) (Account, error) // ErrUnauthenticated
func (s *Service) TopUp(ctx context.Context, c TopUp) (Receipt, error)
func (s *Service) Transfer(ctx context.Context, c Transfer) (Receipt, error)
func (s *Service) Pay(ctx context.Context, c Pay) (Receipt, error)
func (s *Service) History(ctx context.Context, user AccountID, limit int, before *Cursor) (items []HistoryItem, next *Cursor, err error)
func (s *Service) Directory(ctx context.Context, user AccountID) ([]Account, error) // every account except the caller
```

### The store port

```go
type Store interface {
	InTx(ctx context.Context, fn func(Tx) error) error // commit if fn returns nil, else roll back
	Account(ctx context.Context, id AccountID) (Account, bool, error)
	Accounts(ctx context.Context) ([]Account, error)
	// History returns up to limit items older than before (nil means from the newest), newest first.
	History(ctx context.Context, id AccountID, limit int, before *Cursor) ([]HistoryItem, error)
	Seed(ctx context.Context, accounts []Account) error
}

// Tx holds every write. Writes exist only inside InTx, so a write outside a transaction does not compile.
type Tx interface {
	// LockAccounts locks the existing accounts among ids in ascending id order and returns them.
	LockAccounts(ctx context.Context, ids ...AccountID) (map[AccountID]Account, error)
	Idempotency(ctx context.Context, user AccountID, key IdempotencyKey) (IdempotencyRecord, bool, error)
	// Post appends e and adds e.Amount to the account balance in one statement. It returns the new balance.
	// It is the only way to change a balance.
	Post(ctx context.Context, e Entry) (Satang, error)
	SaveIdempotency(ctx context.Context, r IdempotencyRecord) error
}
```

The port has no `SetBalance`. A balance changes only through `Post`, which writes the entry with the same amount, so a balance cannot drift from its ledger through the port.

### One execution path

`TopUp`, `Transfer` and `Pay` each build one `command{op, user, key, counterparty, amount}` and call one private `execute`. A table holds the per-operation differences:

```go
var specs = map[Operation]struct{ payees []AccountKind; out, in EntryType }{
	OpTransfer: {[]AccountKind{KindUser}, EntryTransferOut, EntryTransferIn},
	OpPayment:  {[]AccountKind{KindMerchant, KindBiller}, EntryPayment, EntryPayment},
} // a top up has one credit leg and no counterparty
```

`execute` checks in this order. The first failure returns, and `InTx` rolls back everything.

1. Outside the transaction, shape only. An empty key is `ErrMissingIdempotencyKey`. A key that is longer than 255 bytes, is not valid UTF-8, or holds a control character (NUL included) is `ErrInvalidRequest`. A payer id that does not match `^[a-z0-9-]{1,64}$` is `ErrUnauthenticated`. A counterparty id that does not match it cannot exist, so it is dropped from the lock list and later fails as `ErrNotFound`. No id or key that PostgreSQL `text` would reject ever reaches the store, so both adapters answer the same.
2. `LockAccounts(user, counterparty)`, with duplicates removed. If the payer is missing or is not of kind `user`, `ErrUnauthenticated`.
3. `Idempotency(user, key)`. A record with the same fingerprint returns its stored `Receipt` with `Replayed: true` and writes nothing. A record with a different fingerprint returns `ErrIdempotencyConflict`. This runs before every payload check, so a reused key with any other payload that reaches the core returns `409`, a self transfer or a zero amount included. Only a body the HTTP layer cannot parse (section 6) fails earlier, with `400`.
4. `plan(cmd, locked)` is a pure function. `0 < amount <= MaxAmount`, else `ErrInvalidAmount`. `counterparty != user`, else `ErrSelfTransfer`. A missing counterparty, or one of the wrong kind, returns `ErrNotFound`. A locked payer balance below the amount returns `ErrInsufficientFunds`. Otherwise it returns the entries, debit first, with one new transaction id and one timestamp truncated to microseconds.
5. `Post` each entry, then `SaveIdempotency` with the payer's new balance.

| Rule | Where the core enforces it |
|---|---|
| 1. Insufficient funds cancel | `plan` compares the locked balance and fails before any `Post`. Nothing is written and no record is stored. |
| 2. Duplicates prevented | The key lookup runs after the payer's row is locked, then replays or conflicts. The record is saved in the same transaction as the entries. `PRIMARY KEY (user_id, key)` scopes keys per user. |
| 3. Concurrency safe | `LockAccounts` serialises every movement that touches the same wallet. The fixed lock order prevents deadlocks. |
| 4. Balances correct | Both legs and the record go through one `Tx`. Any error, a failed credit included, rolls back all three. `Post` is the only balance write. |
| Positive amounts, no self transfer, own wallet only | Step 4 checks the first two. The command types make the third impossible to express. |

### Errors

```go
type Error string // the value is the API error code
func (e Error) Error() string { return string(e) }
const (
	ErrInvalidRequest        Error = "invalid_request"         // 400, a malformed idempotency key
	ErrInvalidAmount         Error = "invalid_amount"          // 400
	ErrMissingIdempotencyKey Error = "missing_idempotency_key" // 400
	ErrUnauthenticated       Error = "unauthenticated"         // 401
	ErrNotFound              Error = "not_found"               // 404
	ErrIdempotencyConflict   Error = "idempotency_conflict"    // 409
	ErrInsufficientFunds     Error = "insufficient_funds"      // 422
	ErrSelfTransfer          Error = "self_transfer"           // 422
)
```

`httpapi` also returns `invalid_request` for a body it cannot parse. It maps `wallet.Error` values to statuses with one table. Any other error is `500 {"error":"internal"}` and is logged.

## 4. Concurrency and idempotency

Every money movement runs at READ COMMITTED. Its first statement locks each account it touches, in ascending id order:

```sql
SELECT id, kind, display_name, balance FROM accounts WHERE id = ANY($1) ORDER BY id FOR NO KEY UPDATE;
SELECT ... FROM idempotency_records WHERE user_id = $1 AND key = $2;
WITH e AS (INSERT INTO ledger_entries (...) VALUES (...) RETURNING account_id, amount)
  UPDATE accounts a SET balance = a.balance + e.amount FROM e WHERE a.id = e.account_id RETURNING a.balance;
INSERT INTO idempotency_records (...) VALUES (...);
```

- **Lock order.** Two opposite transfers both lock the lower id first, so they cannot deadlock.
- **`FOR NO KEY UPDATE`, not `FOR UPDATE`.** The design never changes a key column, so the weaker lock is enough. A foreign key check on an insert takes `KEY SHARE` on the referenced account, and `FOR UPDATE` would have to upgrade it. Candidate 3 measured 49 of 50 deadlocks with `FOR UPDATE` when an insert ran before the lock. `FOR NO KEY UPDATE` does not conflict with `KEY SHARE`, so a later reordering of statements cannot bring that deadlock back.
- **Same key, concurrent requests.** Keys are scoped per user, and every movement locks the payer's own row, so two requests with the same key always queue on the same lock. READ COMMITTED takes a new snapshot per statement, so the second request's lookup sees the first one's committed record and replays it. If the first rolled back, there is no record and the second runs. No claim row or pending state is needed. The primary key is a backstop: if a bug skipped the lock, the second insert would fail and roll back its money.
- **Isolation level.** The adapter sets READ COMMITTED explicitly. Under REPEATABLE READ a waiting duplicate fails with `40001` instead of replaying (candidate 3, `isocheck-output.txt`).
- **Replay body.** A replay returns the stored `transaction_id` and `balance`, so its status and body equal the original. The handler adds the header `Idempotent-Replayed: true`.

## 5. Adapters

**`pgstore`.** pgx v5 with a `pgxpool.Pool`. `InTx` uses `pgx.BeginTxFunc` with `pgx.TxOptions{IsoLevel: pgx.ReadCommitted}`. SQL holds no business rule: it locks, reads, posts and saves exactly what the core asks. The DSN is built from `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`, `DB_HOST` (default `localhost`) and `DB_PORT` (default `5432`).

**`memstore`.** One mutex serialises every transaction. `InTx` copies the state, runs `fn` on the copy, and swaps the copy in only when `fn` returns nil. A panic or an error drops the copy. `LockAccounts` leaves unknown ids out of the map. `Post` returns an error on a negative balance, which mirrors the `CHECK`. `SaveIdempotency` returns an error on a duplicate key, which mirrors the primary key. `History` sorts by `created_at` descending, then by insertion order descending.

**Forced credit failure.** One test decorator in `storetest` wraps any `Store` and fails the second `Post`, the credit leg. The debit is already written in the transaction when the credit fails. Neither adapter carries a test switch.

```go
type FailCredit struct{ wallet.Store }
func (f FailCredit) InTx(ctx context.Context, fn func(wallet.Tx) error) error {
	return f.Store.InTx(ctx, func(tx wallet.Tx) error { return fn(&failCreditTx{Tx: tx}) })
}
```

## 6. HTTP API (`internal/httpapi`)

Go 1.22 `net/http` patterns on a `ServeMux`. Routes are exactly the brief's contract, plus one added read:

| Route | Response |
|---|---|
| `GET /healthz` | `200`, no auth, checks the database with a ping |
| `GET /wallets/me` | `200 {"user_id","balance","currency":"THB"}` |
| `GET /transactions?limit=20` | `200 {"items":[...],"next_before":"<cursor>"\|null}` newest first. `limit` defaults to 20, accepts 1 to 100, anything else is `400 invalid_request`. `before=<cursor>` returns the next older page. `next_before` is `null` on the last page, so a client can walk the full list. The cursor is opaque base64url of the last item's `created_at` and entry id, and a malformed cursor is `400 invalid_request` |
| `GET /directory` | `200 {"items":[{"id","kind","name"}]}`, every account except the caller, no balances. Added for the recipient and payee pickers |
| `POST /topups` | `{"amount"}` |
| `POST /transfers` | `{"to_user_id","amount"}` |
| `POST /payments` | `{"payee_id","amount"}` |

- **Check order for a money-moving request:** `X-User-ID` (401), then `Idempotency-Key` present (400 `missing_idempotency_key`), then the body parses (400 `invalid_request`), then the amount is a JSON integer literal (400 `invalid_amount`), then the core, which checks the key before every other payload rule (section 3).
- **Body parsing.** The handler decodes the body into a struct whose `amount` field is a `json.RawMessage` and whose id fields are `string`. One `Decode`, then a second `Decode` must return `io.EOF`, so trailing bytes or a second JSON value are `invalid_request`. A body that is not a JSON object, or an id field that is not a string, is `invalid_request`. Unknown fields are ignored.
- **Amounts.** The raw `amount` must be a JSON number token, so its first byte is a digit or `-`. Then `strconv.ParseInt(raw, 10, 64)` must succeed. A missing amount, `"100"` (a string), `1.5`, `1e3` or an out-of-range integer is `invalid_amount`. An integer such as `0`, `-5` or `100000001` reaches the core, which returns `409` for a reused key and `invalid_amount` otherwise.
- **Authentication.** The middleware calls `Service.Authenticate`. A missing header, a value that is not valid UTF-8, a malformed id, an unknown id, or a merchant or biller id is `401 unauthenticated`. Header bytes go through the core's shape checks before any store call, so PostgreSQL never sees bytes its `text` type rejects.
- **Router errors.** Routes are registered by path, and each handler dispatches on the method. Any other method returns `405 {"error":"method_not_allowed"}` with an `Allow` header. A catch-all `/` handler returns `404 {"error":"not_found"}`. Every error body, the router's included, is JSON.
- **History items.** `{"id","type","amount","counterparty","created_at"}`. `created_at` is RFC 3339 in UTC. `counterparty` is `{"id","kind","name"}`, or `null` for a top up.
- Handlers parse and map errors only. They hold no business rule.

## 7. React web app (`web/`)

Vite, React and TypeScript, current stable versions pinned in `package-lock.json` when P2 starts. React Router for routes and TanStack Query for server state. Vitest, Testing Library and MSW for tests. ESLint with `typescript-eslint` and `eslint-plugin-jsx-a11y`. Phone-first at 375×812.

| Route | Screen | Owner PR |
|---|---|---|
| `/` | หน้าหลัก: balance card "ยอดเงินคงเหลือ", four quick actions, "รายการล่าสุด" with the newest 5 entries | P2 |
| `/history` | รายการ: the full list, 50 entries per page with a "ดูเพิ่มเติม" button that follows `next_before` until it is `null` | P2 |
| `/settings` | ตั้งค่า: placeholder | P2 |
| `/topup` | เติมเงิน: preset amounts and a custom amount, confirm, result | P5 |
| `/transfer` | โอนเงิน: recipient picker from `/directory`, amount, confirm, result | P5 |
| `/scan` | สแกนจ่าย: paste or pick a QR string, confirm, result | P6 |

Bottom navigation has four tabs: หน้าหลัก, สแกนจ่าย, รายการ, ตั้งค่า. P2 registers every route and creates the three P5 and P6 screens as placeholders, so P5 and P6 each edit only their own screen files.

- **Current user.** `stu-001` by default. `?as=<id>` sets the user for that browser tab and is kept in `sessionStorage`. The API client sends it as `X-User-ID`.
- **API client.** `web/src/api/client.ts` calls relative `/api/...` paths. In development, Vite proxies `/api` to the API. In the container, nginx proxies `/api/` to `http://api:8080/`. One origin means the API needs no CORS code. Every error body becomes an `ApiError` with its `code`.
- **Money.** `formatBaht(satang)` returns `฿ 12,450.00` with integer arithmetic: the sign, `Math.trunc(abs / 100)` grouped with `Intl.NumberFormat('en-US')`, and the remainder padded to two digits. `parseBahtInput("12.5")` returns `1250` by string parsing with `^\d+(\.\d{1,2})?$`, never by multiplying a float.
- **Labels in history.** `topup` is เติมเงิน, `transfer_in` is รับเงิน, `transfer_out` is โอนเงิน, a `payment` to a merchant is จ่ายเงิน, and a `payment` to a biller is จ่ายบิล. The amount shows a sign and is green for money in and red for money out. Times use `Asia/Bangkok`: today's entries show `10:24`, older ones show the date and time.
- **Idempotency in the UI.** One shared `ConfirmStep` component (P2) creates a key with `crypto.randomUUID()` when it opens and reuses it for every retry of that submit. The confirm button is disabled while a request is in flight. A new confirm step gets a new key. After success, TanStack Query invalidates the wallet and the history.
- **QR strings.** `parseQr("wallet://pay?payee=mer-canteen&amount=4500")` returns `{payee, amount?}` or an error. An amount in the QR is filled in and locked. Without one, the user types it. The Scan screen offers a paste field and a list of demo QR codes for both merchants and both billers. Bill payments start here.
- **Errors in Thai.** One table maps each error code to a Thai message, for example `insufficient_funds` to "ยอดเงินไม่เพียงพอ".
- **Accessible names.** Every action is a real `<button>` with a Thai name, every input has a `<label>`, the balance card is a `region` named "ยอดเงินคงเหลือ", and each list is a `list` named by its heading. Browser automation finds controls by role and name.

## 8. Docker Compose and local stacks

`docker-compose.yml` runs three services: `db` (exists today), `api` (`Dockerfile.api`, distroless static image) and `web` (`web/Dockerfile`, nginx). `api` waits for a healthy `db`, and `web` waits for `api`.

- `db` publishes no host port. Only `api` and `web` publish, on `${CW_API_HOST_PORT:-8080}` and `${CW_WEB_HOST_PORT:-3000}`, bound to `127.0.0.1`. The deployed stack therefore owns only 8080 and 3000, as CLAUDE.md requires, and no stack ever takes 5432. Go tests reach PostgreSQL through `scripts/test-pg.sh`, not through the Compose database.
- `db` and `api` read `.env.local` through `env_file: ${CW_ENV_FILE:-.env.local}`. `api` also gets `DB_HOST: db` in `environment`.
- `CW_API_HOST_PORT`, `CW_WEB_HOST_PORT` and `CW_ENV_FILE` are shell variables for Compose interpolation. Compose never reads an `env_file` for interpolation, and the brief forbids a project `.env` file, so they do nothing inside `.env.local` (interrogate finding 5). `scripts/stack.sh` exports them, and they do not go in `.env.example`.
- A worktree has no `.env.local`, because git ignores it. `scripts/stack.sh <project> <api_port> <web_port> up|down` exports `CW_ENV_FILE=$HOME/.config/campus-wallet-demo/.env.local`, the same file the deploy job uses, so an owner never reads or copies a secret. Each owner runs its own project `cw-<key>` on its own ports, so stacks never collide with each other or with the deployed `campus-wallet-deploy` stack.
- A plain `docker compose up` in the main checkout uses 8080 and 3000, the same ports as the deployed stack, so on the demo machine it runs only while the deployed stack is down. Everyday local runs use `scripts/stack.sh` on other ports.
- New variables for `.env.example`: `DB_HOST` and `DB_PORT`, which the API reads. A safety plugin stops agents from editing `.env*` files, so the P3 owner asks the operator to add them by hand with placeholder values `localhost` and `5432`.

## 9. CI and deploy

- **`ci-go.yml`** (P1, extended in P3). `pull_request`, `runs-on: ubuntu-latest`. `setup-go` from `go.mod`, `gofmt -l` must print nothing, `go vet ./...`, `golangci-lint` v2 through its action, `go test -race ./...`. From P3, a `postgres:16-alpine` service container with test credentials, `CW_TEST_DATABASE_URL` pointing at it, and `CW_REQUIRE_PG=1`.
- **`ci-web.yml`** (P2). `setup-node` 24, `npm ci`, `npm run lint`, `npm run typecheck`, `npm test`, `npm run build`, all in `web/`.
- **`ci-stack.yml`** (P4). Writes a throwaway `.env.local` with CI-only test values, runs `docker compose up -d --build --wait`, then `scripts/smoke.sh http://127.0.0.1:8080 http://127.0.0.1:3000`. No repository secrets.
- **`deploy.yml`** (P7). `push` to `main` and `workflow_dispatch`, `runs-on: [self-hosted, campus-wallet-demo]`, one concurrency group. It copies `$HOME/.config/campus-wallet-demo/.env.local` into the checkout, runs `docker compose -p campus-wallet-deploy up -d --build --wait`, then `scripts/smoke.sh` against ports 8080 and 3000. No `pull_request` trigger.

## 10. Test strategy per brief rule

PostgreSQL tests read `CW_TEST_DATABASE_URL` and create a fresh database per test from a migrated template. They skip when the variable is unset, unless `CW_REQUIRE_PG=1`, which turns a skip into a failure. CI sets it, so a PostgreSQL test can never pass by being skipped. `scripts/test-pg.sh` starts a throwaway `postgres:16-alpine` container with test-only credentials on a free port, runs `go test -race ./...` against it, and removes it.

`storetest.Run(t, newStore)` holds the rule suite. `memstore` and `pgstore` both call it. Every rule test registers `storetest.CheckLedger` in `t.Cleanup`.

| Rule | Proof |
|---|---|
| 1. Insufficient funds cancel | `TestRules/InsufficientFunds_NoWrites` on both adapters: balances, entry count and record count unchanged, and a retry with the same key after a top up succeeds. HTTP test for `422 insufficient_funds`. UI test and walk that show "ยอดเงินไม่เพียงพอ". |
| 2. Duplicates prevented | `TestRules/Idempotency_Replay`, `_Conflict` and `_ScopedPerUser` on both adapters. `TestPG_SameKeyConcurrent_MovesOnce`: 20 concurrent requests with one key, one movement, 20 identical bodies. HTTP test: a replay returns a byte-identical body and status, and a missing key returns `400`. UI test: a double click sends one key. |
| 3. Concurrency safe | `TestPG_ConcurrentDebits_NeverNegative`: 50 concurrent debits where only N fit, exactly N applied, the rest `insufficient_funds`, the balance never negative. `TestPG_OppositeTransfers_NoDeadlock`: 100 opposite transfers, 0 deadlocks. |
| 4. Balances correct | `TestRules/ForcedCreditFailure_RollsBack` with `FailCredit` on both adapters, required on PostgreSQL: no balance change, no entry, no record, and a retry with the same key runs fresh. `TestRules/RandomOperations_LedgerBalanced`: 500 seeded random operations with `CheckLedger` after each. On PostgreSQL, two SQL invariant queries return 0 rows. |
| Positive amounts, self transfer, own wallet | Core table tests for `invalid_amount` and `self_transfer`. HTTP table test for every amount shape in section 6. Commands have no source field. |
| Same answer on both adapters | `TestRules/HostileInputs` on both adapters: ids and keys holding NUL, a `0xff` byte or 300 bytes return the same 401, 404 or 400 and never 500. `TestRules/Idempotency_Conflict` includes a reused key with a self transfer and with a zero amount, both `409`. |
| Every error is JSON | `TestAPI_RouterErrors`: an unknown path is `404 {"error":"not_found"}` and a wrong method is `405 {"error":"method_not_allowed"}`. `TestAPI_Errors` covers a string amount and trailing body bytes. |
| History reaches the full list | `TestRules/History_Paging` on both adapters: 120 entries walked in pages of 50 by `before` return all 120 once, newest first. |

## 11. Arena synthesis

Three Opus runners each designed the data model and core and proved their locking and idempotency choice against PostgreSQL 16. The output is in `$EVIDENCE_DIR/coordinator/arena/`.

- **Convergence.** All three put the balance on the account row, lock rows at READ COMMITTED in ascending id order, decide funds in Go against the locked balance, store only successful results, force the credit failure with a test decorator, and use one mutex with copy-on-commit for the fake.
- **Base: candidate 1.** It has the smallest port, no claim row, and same-key requests that queue on the payer's lock. It ran 35 checks with 0 failures, including a negative control without the lock.
- **Grafts.** From candidate 3: `FOR NO KEY UPDATE`, the explicit READ COMMITTED, and a fresh database per test from a template. From candidates 2 and 3: `Post` as one SQL statement. From candidate 2: `MaxAmount` and `CheckLedger` registered in `t.Cleanup`.
- **Rejected.** Candidate 2 stored the idempotency result on a `transactions` row. That couples the replay record to one table shape for no gain over a separate record. Candidate 3 claimed the key with an insert before locking. That adds a claim step the payer lock already covers.
- **Cross-judge skipped.** arena wants a judge from another vendor. CLAUDE.md allows only Opus.
- **Verification.** Candidate 1's prototype, rerun with `FOR NO KEY UPDATE` on a fresh PostgreSQL 16 container, printed `RESULT: 0 failed checks`, with 100 opposite transfers and 0 deadlocks (`graft-verify-output.txt`).

## 12. Interrogate findings and fixes

Three Opus adversaries tried to break this design with runs. Their outputs are in `$EVIDENCE_DIR/coordinator/interrogate/`. The coordinator reran every finding, and seven held.

| # | Finding, proven by a run | Fix in this design |
|---|---|---|
| 1 | A `json.Number` field accepts `"100"`, and one `Decode` ignores trailing bytes and a second JSON value (all three adversaries) | Section 6: `amount` is a `json.RawMessage` that must be a number token, and a second `Decode` must return `io.EOF` |
| 2 | An id or key holding NUL or a `0xff` byte returns 500 on PostgreSQL but 401, 404 or 201 on the fake (all three) | Section 3 step 1: the core checks the shape of ids and keys before any store call. Test `TestRules/HostileInputs` on both adapters |
| 3 | A reused key with a self transfer or a zero amount returned 422 or 400, not the 409 the design claimed (all three) | Section 3: the key lookup now runs before every payload rule |
| 4 | The deployed stack's `db` bound 5432 and collided with a plain `docker compose up` (adversary 3) | Section 8: `db` publishes no host port |
| 5 | `CW_*` variables set in `.env.local` do not reach Compose interpolation (adversaries 1 and 2) | Section 8: they are shell variables set by `scripts/stack.sh` and stay out of `.env.example` |
| 6 | With `limit` capped at 100 and no cursor, entries past the 100th were unreachable, but the brief's History is "the full list" (adversary 1) | Section 6: `before` cursor and `next_before`. Section 7: History pages by 50 with "ดูเพิ่มเติม" |
| 7 | Go's `ServeMux` answers 404 and 405 in plain text (adversary 1) | Section 6: path routes with method dispatch, JSON 404 and 405 |

Dropped: one finding said the `MaxAmount` cap changes the brief's `invalid_amount` meaning. The operator chose that cap in Decisions 3. Every adversary also confirmed that the one-statement `Post` works under `FOR NO KEY UPDATE`.

## Decisions

The operator answered these on 2026-11-30 during `/cw-specify`.

1. **Who signs in.** "Students only". Only accounts of kind `user` authenticate. `X-User-ID` with a merchant or biller id returns `401 unauthenticated`, from both `Service.Authenticate` and step 2 of `execute`.
2. **Top up in history.** "counterparty: null". A `topup` item has `"counterparty": null`, and the UI labels it เติมเงิน with no name.
3. **Amount cap.** "1,000,000 baht cap". An amount above `MaxAmount`, 100,000,000 satang, returns `400 invalid_amount`.
4. **Backlog questions.** "Accept all 8". Bill payments start from Scan to pay. Recipients come from `GET /directory`. `?as=` switches the user per tab. A QR amount is locked. One idempotency key per confirm step. Top-up presets are 100, 500 and 1,000 baht plus a custom amount. History loads 50 entries per page and pages to the full list (interrogate finding 6). Times use Asia/Bangkok.
