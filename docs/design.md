# Campus Wallet MVP: design

Status: proposed at Gate 1. `docs/brief.md` stays the source of truth. This file is the contract every PR owner builds against. A PR that must deviate says so in its description and updates this file in the same PR.

**Goal.** A student opens a phone-sized web page, sees a correct baht balance, tops up (simulated), transfers to another student, pays a merchant or a bill from a QR string, and reads their history. Every money movement provably obeys the brief's four rules against real PostgreSQL. Simulated funds only.

## 1. Decisions settled with the operator

| Question | Decision |
|---|---|
| How a bill payment starts | Both. The สแกนจ่าย screen offers demo QR chips for merchants and billers, and a separate จ่ายบิล screen (`/bills`) lists billers. Home links to it from a จ่ายบิล card below the four quick actions. Both call `POST /payments`. |
| Who the current user is | A switcher in the Home header lists all seven seeded accounts (students, merchants, billers). The API accepts every seeded account except the internal `sys-topup` as `X-User-ID`, and the same rules apply to all of them. |
| `.env.example` | The operator allows agents to read and edit `.env.example`. `.env.local` stays off limits. |

## 2. Decisions taken by default (reversible, reported)

| Topic | Default | Why |
|---|---|---|
| Top-up counterparty | `counterparty: null` | The brief's `kind` enum has no system value. |
| Replay after a failed attempt | A failed attempt stores nothing, so a replay re-evaluates against the current balance. | Rule 1 says nothing is written. |
| Transfer to a non-user, payment to a user | `404 not_found` | The brief's only code for a wrong recipient or payee. |
| Amount format | JSON integer literal only (`^[0-9]+$`). `"100"`, `1.5`, `1e3`, `0`, `-1` give `invalid_amount`. | "Amount is not a positive integer." |
| Amount cap | `MaxAmount = 100_000_000` satang (฿1,000,000) per command, above it `invalid_amount`. | Keeps every SUM far from int64 overflow. |
| `limit` | Default 20, allowed 1..100, anything else `400 invalid_request`. | |
| Idempotency key | 1..255 printable ASCII. Longer gives `400 invalid_request`. | |
| Error precedence | `401` auth, then `400 missing_idempotency_key`, `400 invalid_request` (body), `400 invalid_amount`, `422 self_transfer`, then inside the transaction: replay or `409`, `404`, `422 insufficient_funds`. | Auth first, cheap checks before the database. |
| Extra endpoint | `GET /accounts` (no auth) returns the directory of the seven accounts for the switcher and pickers. `GET /wallets/me` also returns `name` and `kind`. | The brief allows added endpoints and fields. |
| Payee's view of a payment | `type: "payment"`, positive amount, counterparty is the payer. | Sign comes from the ledger entry, never from the kind. |

## 3. Repository layout

```
api/                      Go 1.27 module campuswallet/api (own go.mod so node_modules never enters ./...)
  cmd/api/main.go         config, pgxpool, migrate, seed, http.Server, graceful shutdown
  migrations/0001_init.sql, embed.go
  internal/wallet/        THE money core: types, errors, ParseAmount, Fingerprint, Plan, Service, SQL
  internal/httpapi/       thin handlers, auth, error mapping, routes
  Dockerfile, .golangci.yml
web/                      Vite + React 19 + TypeScript, mobile first
  src/lib/                money, qr, api client, session, labels, idempotency
  src/screens/            one file per route
  src/components/         shared UI
  Dockerfile, nginx.conf
scripts/dev-stack.sh      per-worktree Compose stack (own project name and ports)
scripts/smoke/*.sh        live checks run by CI and deploy; each PR adds its own file
.github/workflows/ci.yml  pull_request on ubuntu-latest
.github/workflows/deploy.yml  push to main and workflow_dispatch on [self-hosted, campus-wallet-demo]
```

## 4. Data model (`api/migrations/0001_init.sql`)

Three tables. The account row is the wallet: each account has exactly one THB wallet. There is no stored balance. A balance is `SUM(ledger_entries.amount)` for the account, so rule 4 ("balance equals sum of entries") holds by construction.

```sql
CREATE TABLE accounts (
  id           text PRIMARY KEY,
  kind         text NOT NULL CHECK (kind IN ('user','merchant','biller','system')),
  display_name text NOT NULL,
  currency     char(3) NOT NULL DEFAULT 'THB' CHECK (currency = 'THB')
);

-- One row per successful money movement. Also the idempotency record (failures store nothing).
CREATE TABLE transactions (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  kind            text   NOT NULL CHECK (kind IN ('topup','transfer','payment')),
  actor_id        text   NOT NULL REFERENCES accounts(id),
  amount          bigint NOT NULL CHECK (amount > 0),
  idempotency_key text   NOT NULL CHECK (length(idempotency_key) BETWEEN 1 AND 255),
  request_hash    bytea  NOT NULL CHECK (length(request_hash) = 32),
  reply_balance   bigint NOT NULL,           -- frozen 201 body; never read for decisions
  created_at      timestamptz NOT NULL DEFAULT clock_timestamp(),
  UNIQUE (actor_id, idempotency_key)         -- keys scoped per user
);

CREATE TABLE ledger_entries (
  id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  transaction_id uuid   NOT NULL REFERENCES transactions(id),
  account_id     text   NOT NULL REFERENCES accounts(id),
  amount         bigint NOT NULL CHECK (amount <> 0),   -- signed satang
  UNIQUE (transaction_id, account_id)
);
CREATE INDEX ledger_entries_account_idx ON ledger_entries (account_id, id DESC) INCLUDE (amount, transaction_id);
```

A synthetic account `sys-topup` (kind `system`) is the source of simulated money. Every transaction is exactly two entries that sum to zero, top-ups included. `sys-topup` goes negative by design and cannot authenticate.

**Safety nets in the database.** They only catch bugs. Go decides every rule and returns the typed 4xx. A constraint or trigger firing maps to a 500, never to a 4xx.

| Net | Mechanism |
|---|---|
| Append-only ledger | `BEFORE UPDATE OR DELETE` row triggers and `BEFORE TRUNCATE` statement triggers on `transactions` and `ledger_entries` raise. |
| Balanced transaction | Deferred constraint trigger on `ledger_entries`: at COMMIT each transaction has exactly 2 entries summing to 0. |
| Balance floor | Same deferred trigger: for a negative entry on a non-`system` account, `SUM(amount) >= 0` for that account at COMMIT. Raises SQLSTATE 23514. |

**Seed** runs at every startup after migrations. `ON CONFLICT (id) DO NOTHING` makes it idempotent, and inserting no entries makes every wallet start at 0.

```sql
INSERT INTO accounts (id, kind, display_name) VALUES
  ('stu-001','user','Demo Student A'), ('stu-002','user','Demo Student B'), ('stu-003','user','Demo Student C'),
  ('mer-canteen','merchant','โรงอาหารกลาง (demo)'), ('mer-bookstore','merchant','ร้านหนังสือ (demo)'),
  ('bill-water','biller','ค่าน้ำ (demo)'), ('bill-electric','biller','ค่าไฟ (demo)'),
  ('sys-topup','system','Simulated top-up source')
ON CONFLICT (id) DO NOTHING;
```

Migrations: embedded `*.sql`, applied in order under `pg_advisory_lock` by a small runner that records versions in `schema_migrations`. No migration library.

## 5. Money core (`api/internal/wallet`)

Every rule in the brief is decided here, in Go. Handlers only parse transport. SQL only locks, reads and appends. A transfer traces through three files: `httpapi/money.go`, `wallet/core.go`, `wallet/pg.go`. No `Store` interface: rules are tested through the pure `Plan`, orchestration against real Postgres.

```go
type AccountID string
type Kind string        // "topup" | "transfer" | "payment"
type AccountKind string // "user" | "merchant" | "biller" | "system"
type Code string        // exactly the brief's error codes
type Error struct{ Code Code }   // ErrInvalidRequest, ErrInvalidAmount, ErrMissingKey, ErrUnauthenticated,
                                 // ErrNotFound, ErrIdempotencyConflict, ErrInsufficientFunds, ErrSelfTransfer

type Command struct {
	Actor          AccountID
	IdempotencyKey string
	Kind           Kind
	Counterparty   AccountID // empty for topup
	Amount         int64     // satang, already parsed
}
type Result struct{ TransactionID string; Balance int64; Replayed bool }

func ParseAmount(raw json.RawMessage) (int64, error)  // ^[0-9]+$, fits int64, 1..MaxAmount
func Fingerprint(c Command) [32]byte                  // sha256("v1|"+kind+"|"+counterparty+"|"+amount)
func Plan(c Command, actorBalance int64, cp *Account) (Posting, error) // pure; owns every rule

func (s *Service) Authenticate(ctx, rawID string) (AccountID, error) // any kind except system
func (s *Service) Execute(ctx, c Command) (Result, error)
func (s *Service) Wallet(ctx, actor AccountID) (Wallet, error)
func (s *Service) History(ctx, actor AccountID, limit int) ([]HistoryItem, error)
func (s *Service) Accounts(ctx) ([]Account, error)
```

`Command` has no "from" field. The debited account is always the actor (or `sys-topup` for a top-up), so the type itself enforces "a user can only debit their own wallet".

**`Execute`, step by step** (READ COMMITTED, set explicitly):

| # | Step | Lock | Decides |
|---|---|---|---|
| 0 | Go: key present and valid, `Fingerprint` | none | |
| 1 | `BEGIN ISOLATION LEVEL READ COMMITTED` | | |
| 2 | `SELECT kind FROM accounts WHERE id=$actor FOR NO KEY UPDATE` | the actor row, to commit | serializes all money commands of one actor |
| 3 | `SELECT id, request_hash, reply_balance FROM transactions WHERE actor_id=$1 AND idempotency_key=$2` | none | hash equal: replay stored body. Different: `409`. Then ROLLBACK, nothing written |
| 4 | `SELECT id, kind, display_name FROM accounts WHERE id=$cp` (not for top-up) | none | input to `Plan` |
| 5 | `SELECT COALESCE(SUM(amount),0) FROM ledger_entries WHERE account_id=$actor`, a separate statement after step 2 | none | input to `Plan` |
| 6 | `Plan(c, balance, cp)` | | `404`, `422 self_transfer`, `422 insufficient_funds`. ROLLBACK, nothing written |
| 7 | `INSERT INTO transactions ... RETURNING id` | FK takes KEY SHARE on the actor (own lock) | |
| 8 | `INSERT INTO ledger_entries` debit and credit in one statement | FK KEY SHARE on the payee; never blocks | |
| 9 | `COMMIT`; deferred safety nets run | releases | debit and credit commit together or not at all |

Why this is safe:
- **Concurrent debits (rule 3).** Every debit of a wallet happens inside a transaction holding that wallet's row lock. The SUM runs after the lock as its own statement, so READ COMMITTED gives it a fresh snapshot that includes the previous holder's commit. Credits only add, so they never invalidate a funds check and need no lock. A busy merchant never queues.
- **No deadlock.** Each transaction takes exactly one exclusive row lock. `FOR NO KEY UPDATE` does not conflict with the KEY SHARE that foreign-key checks take, so no cycle can form. `FOR UPDATE` would deadlock opposite transfers; a test pins this.
- **Same-key race (rule 2).** Two requests with one key serialize on the actor lock. The second runs step 3 after the first commits and replays its body. If the first rolled back, the second runs as a first request. `UNIQUE(actor_id, idempotency_key)` is the backstop.
- **Trap pinned by a test.** REPEATABLE READ would reuse the snapshot taken before the lock wait and double-spend. The isolation level is set explicitly and `TestConcurrentDebitsNeverOverdraw` fails under REPEATABLE READ.

`reply_balance` is the actor's balance right after this movement. An incoming credit that commits during the request is not reflected in that one 201 body. `GET /wallets/me` always recomputes.

**History.** One query: the viewer's entries joined to their transaction and to the other entry of that transaction, ordered by entry id descending, `LIMIT $2`. Go maps each row: `topup` gives `topup` with `counterparty: null`; `transfer` with a negative entry gives `transfer_out`, positive gives `transfer_in`; `payment` gives `payment` with the entry's own sign (negative for the payer, positive for the payee).

**Tests** (`api/internal/wallet`, real PostgreSQL 16 through testcontainers-go; one container per package, a migrated and seeded template database, `CREATE DATABASE t_<n> TEMPLATE` per test, pool `MaxConns` set explicitly). Every test registers a cleanup that asserts the invariants: for every non-system account the balance read through `Service.Wallet` equals the raw SQL SUM and is `>= 0`; every transaction has two entries summing to 0; the sum of all entries is 0.

| Rule | Tests (literal values in each) |
|---|---|
| 1 | `TestInsufficientFunds_WritesNothing`, `TestPayFromEmptyWallet`, `TestExactBalanceSucceeds` |
| 2 | `TestReplaySamePayload` (original body, not current balance), `TestSameKeyDifferentPayload`, `TestSameKeyDifferentEndpoint`, `TestKeysScopedPerUser`, `TestReplayAfterInsufficientFunds`, `TestSameKeyConcurrent` (20 goroutines, one transaction), `TestSameKeyConcurrentDifferentPayload` |
| 3 | `TestConcurrentDebitsNeverOverdraw` (50 x 3000 from 100000: 33 succeed, 17 insufficient, 1000 left), `TestOppositeTransfersNoDeadlock`, `TestConcurrentCreditsToMerchant`, `TestConcurrent_MixedLoad` (random ops, 10% key reuse, conservation) |
| 4 | `TestAtomicRollback` (fault hook after the append; nothing persists; key not burned), `TestLedgerAppendOnly`, `TestUnbalancedPostingRejected`, `TestNegativeBalanceRejectedByNet`, `TestBalanceEqualsSum` |
| Other | `TestPlan` (pure table), `TestParseAmount`, `TestFingerprint`, `TestAuthenticate` (merchant ok, `sys-topup` and unknown 401), `TestSeedIdempotent`, `TestHistory` (types, signs, order, limit, payee view) |

## 6. HTTP API (`api/internal/httpapi`)

Go `net/http` ServeMux with method patterns. No framework. Routes exactly as the brief, plus `GET /accounts`.

- Middleware order per money route: `X-User-ID` through `Service.Authenticate` (`401`), then `Idempotency-Key` present (`400 missing_idempotency_key`), then strict JSON decode with `DisallowUnknownFields` and a 4 KiB body cap (`400 invalid_request`), then `wallet.ParseAmount` on the raw `amount` (`400 invalid_amount`), then `Service.Execute`.
- Error mapping is one table from `wallet.Code` to status. Any other error logs and returns `500 {"error":"internal"}`.
- A replay returns the same status and byte-identical body.
- Tests: `httptest` server against real Postgres covering every row of the brief's error table and every success shape, plus `scripts/smoke/10-api.sh` (curl) for the live stack.

## 7. Web app (`web/`)

Vite, React 19, TypeScript strict, react-router (declarative), ESLint, Vitest with Testing Library. No state library: one small typed fetch client and per-screen hooks. Plain CSS with custom properties, mobile first, max width 480 px centered. Thai font bundled with `@fontsource` so the demo works offline.

| Route | Screen | Owner PR |
|---|---|---|
| `/` | หน้าหลัก: user switcher, balance card, four quick actions, จ่ายบิล card, รายการล่าสุด (5 items) | P6 |
| `/topup` | เติมเงิน: preset chips ฿100 / ฿500 / ฿1,000 and a custom amount | P7 |
| `/transfer` | โอนเงิน: recipient picker (other users), amount | P7 |
| `/scan` | สแกนจ่าย: paste box, demo QR chips, confirm sheet, amount input when the QR has none | P8 |
| `/bills` | จ่ายบิล: biller list, amount, confirm | P8 |
| `/history` | รายการ: full list, newest first | P6 |
| `/settings` | ตั้งค่า: placeholder | P5 |

Bottom navigation: หน้าหลัก, สแกนจ่าย, รายการ, ตั้งค่า.

Shared library (P5), each pure and unit tested:
- `money.ts`: `formatBaht(satang)` gives `฿ 12,450.00`, and `formatSigned` gives `+฿ 1,500.00` / `−฿ 45.00`, with integer math only. `parseBahtInput("12.5")` gives `1250`; more than two decimals, zero, negatives and junk are rejected. `Satang` is a branded number.
- `qr.ts`: `parseQr("wallet://pay?payee=mer-canteen&amount=4500")` gives `{payeeId, amount?}` or a typed error (wrong scheme or host, missing payee, bad amount). `new URL` puts `pay` in `host` with an empty `pathname`, so match on `protocol === "wallet:"` and `host === "pay"`. Validate `amount` with `/^[1-9][0-9]*$/` before converting: `Number` accepts `""`, `"45.00"`, `"1e3"` and `"0x10"`, and `parseInt("1e3")` is 1.
- `api.ts`: typed client for every endpoint. Sends `X-User-ID` from the session. Parses responses at the boundary. Maps error codes to Thai messages in one table (`insufficient_funds` gives "ยอดเงินไม่เพียงพอ", and so on).
- `useMoneyCommand`: owns the `Idempotency-Key`. A new key (`crypto.randomUUID()`) per intent; the same key on a retry of the same payload; a new key after success or after the user edits the payload; the submit button is disabled while in flight.
- `labels.ts`: one table from (`type`, sign, counterparty kind) to the Thai label: topup เติมเงิน, transfer_in รับเงิน, transfer_out โอนเงิน, payment to a merchant จ่ายเงิน, payment to a biller จ่ายบิล, incoming payment รับชำระ.
- `session.tsx`: current account id in React context, persisted to `localStorage` (try/catch), default `stu-001`.
- Times show in `Asia/Bangkok`, Gregorian calendar.

The browser only talks to `:3000`. nginx in the web container serves the build and proxies `/api/*` to `api:8080`; the Vite dev server proxies the same path to `VITE_API_TARGET`. No CORS.

## 8. Docker Compose

`docker-compose.yml` keeps the existing `db` service and adds `api` and `web`.

- `db`: `127.0.0.1:${DB_HOST_PORT:-5432}:5432`.
- `api`: multi-stage build to a small Alpine image, `env_file: .env.local`, `DB_HOST=db`, `127.0.0.1:${API_HOST_PORT:-8080}:8080`, waits for `db` healthy, healthcheck on `/healthz`.
- `web`: Node build stage to nginx, `127.0.0.1:${WEB_HOST_PORT:-3000}:80`, waits for `api` healthy.
- The API builds its DSN from the existing `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB` plus `DB_HOST` (default `localhost`) and `DB_PORT` (default `5432`). New variables go to `.env.example` with placeholders.

**Parallel stacks.** `scripts/dev-stack.sh <slot> [up|down|ps]` runs Compose with project `cw-<slot>` and ports DB `25400+slot`, API `28000+slot`, web `23000+slot`. If the worktree has no `.env.local`, it copies the main checkout's file without printing it. Slot N belongs to PR PN. The deployed stack keeps project `campus-wallet-deploy` and ports 5432, 8080, 3000. Go tests never need a stack: testcontainers gives each test package its own throwaway database.

## 9. CI and deploy

`ci.yml`, on `pull_request` (any base, so stacked PRs run), `runs-on: ubuntu-latest`:
- `go`: `gofmt -l` empty, `go vet ./...`, golangci-lint v2.15 through the official action, `go test -race ./...` (testcontainers uses the runner's Docker).
- `web`: `npm ci`, `npm run lint`, `npm run typecheck`, `npm test`, `npm run build`.
- `stack`: writes a throwaway `.env.local` with random values, `docker compose up -d --build --wait`, runs every `scripts/smoke/*.sh` against ports 8080 and 3000, then `docker compose down -v`.

`deploy.yml`, on `push` to `main` and `workflow_dispatch`, `runs-on: [self-hosted, campus-wallet-demo]`, `concurrency: deploy`: checkout, then `scripts/deploy.sh`. The script, not a separate workflow step, copies `$HOME/.config/campus-wallet-demo/.env.local` into the checkout, runs Compose project `campus-wallet-deploy` (`up -d --build --wait --remove-orphans`), then the smoke scripts. No secrets in workflow files or repository secrets. Agents never run the deploy; they verify `scripts/deploy.sh` with another project name and other ports.

## 10. Risks the design accepts

- No database CHECK can hold a SUM, so the floor is a deferred trigger plus the lock discipline, both pinned by tests.
- Every history and balance read sums an account's entries. At demo scale this is an index range scan of a few hundred rows. A checkpoint table waits for a measured need.
- A 201 body can miss an incoming credit committed during the request. `GET /wallets/me` is always exact.
