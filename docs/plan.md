# Campus Wallet plan (round r3)

The plan is a checklist. Each owner session runs its PR's boxes in order, and the operator audits the result from the evidence in Jira. The design behind every PR is in `docs/design.md`. Scope is Option A from `docs/backlog.md`, the full brief MVP.

## What changes

`main` holds the brief, the harness and a Compose file with only PostgreSQL. After this plan, `main` holds the Go API with its money core and both adapters, the React app with every screen in the brief, CI for Go, web and the full stack, and a deploy job on the self-hosted runner. Each of the four money rules is proven by named tests against real PostgreSQL.

## PRs in landing order

| PR | Title | Wave | Depends on | Branches from |
|---|---|---|---|---|
| P0 | docs: design and plan | 0 | none | `main` |
| P1 | Money core, in-memory fake, rule suite, Go CI | 1 | P0 | `main` |
| P2 | Web foundation: shell, Home, History, Settings | 1 | P0 | `main` |
| P3 | PostgreSQL adapter, concurrency and rollback proofs | 2 | P1 | P1 when it is verified green, else `main` |
| P4 | HTTP API and the runnable Compose stack | 3 | P2, P3 | `main` after P2 merges, stacked on P3 if P3 is not merged yet |
| P5 | Top up and Transfer screens | 4 | P4 | `main` after P4 merges |
| P6 | Scan to pay screen with bill payments | 4 | P4 | `main` after P4 merges |
| P7 | Deploy workflow on the self-hosted runner | 4 | P4 | `main` after P4 merges, lands last |

The backlog's story 4 (web shell) is P2 here, because it needs only the API contract and can run beside the core in wave 1. The count is still seven build PRs plus P0.

## Dependency graph

```text
P0 ──┬── P1 ── P3 ──┐
     └── P2 ────────┴── P4 ──┬── P5
                             ├── P6
                             └── P7  (lands last)
```

- Wave 1 runs P1 and P2 at once. P1 is Go only and P2 is `web/` only.
- Wave 4 runs P5, P6 and P7 at once. P2 registers every route and creates the P5 and P6 screens as placeholders, so P5 and P6 each edit only their own screen files.
- The operator merges one PR at a time. P7, the deploy PR, merges last, so the first deploy ships the whole app.

## Files each PR may touch

PRs in the same wave touch disjoint files.

| PR | Files |
|---|---|
| P0 | `docs/backlog.md`, `docs/design.md`, `docs/plan.md` |
| P1 | `go.mod`, `go.sum`, `.golangci.yml`, `internal/wallet/*.go`, `internal/wallet/memstore/**`, `internal/wallet/storetest/**`, `.github/workflows/ci-go.yml`, `CLAUDE.md` (Go commands only) |
| P2 | `web/**` except `web/Dockerfile` and `web/nginx.conf`, `.github/workflows/ci-web.yml` |
| P3 | `internal/wallet/pgstore/**`, `internal/wallet/storetest/**` (additions only), `scripts/test-pg.sh`, `.github/workflows/ci-go.yml`, `go.mod`, `go.sum` |
| P4 | `internal/httpapi/**`, `cmd/api/**`, `web/src/api/**` (contract fixes only), `Dockerfile.api`, `.dockerignore`, `web/Dockerfile`, `web/nginx.conf`, `docker-compose.yml`, `scripts/stack.sh`, `scripts/smoke.sh`, `.github/workflows/ci-stack.yml`, `CLAUDE.md` (web and stack commands), `README.md`, `go.mod`, `go.sum` |
| P5 | `web/src/screens/TopUp.tsx`, `web/src/screens/TopUp.test.tsx`, `web/src/screens/Transfer.tsx`, `web/src/screens/Transfer.test.tsx` |
| P6 | `web/src/screens/Scan.tsx`, `web/src/screens/Scan.test.tsx`, `web/src/qr.ts`, `web/src/qr.test.ts` |
| P7 | `.github/workflows/deploy.yml`, `docs/deploy.md` |

## Verification rules for every PR

- The unit box needs the named tests green in CI at the PR head, plus the failing run of each new test kept in `commands.log` before the fix.
- The live box drives the real surface with the scenario and the pass predicate given. For UI, Claude in Chrome at 375×812 against the owner's own stack (`scripts/stack.sh cw-<key> ...` from P4 on), with a GIF per flow.
- The perf box names the metric, the probe, the baseline and the number that fails.
- Every PR waits for `ac-verifier` PASS, the human verification comment in Jira, and a human merge.

---

## P0. docs: design and plan

- [ ] Depends on: none.
- [ ] Files: `docs/backlog.md`, `docs/design.md`, `docs/plan.md`.
- [ ] The one change: commit the backlog, design and plan so every owner branches from a `main` that has them.
- [ ] Result you see: the three files on `main`.
- [ ] Unit: n/a, documents only.
- [ ] Live: the operator reads the PR diff.
- [ ] Perf: n/a, documents only.

Acceptance criteria

- **AC1.** Given the approved plan, when P0 merges, then `docs/backlog.md`, `docs/design.md` and `docs/plan.md` on `main` match the files approved at Gate 1. Proof: command `git diff <gate1-sha> origin/main -- docs/` prints nothing.

## P1. Money core, in-memory fake, rule suite, Go CI

- [ ] Depends on: P0.
- [ ] Files: see the table.
- [ ] The one change: the `wallet` core with its store port, `Service`, the `memstore` fake, and the shared `storetest` rule suite, run on the fake, with Go CI.
- [ ] Result you see: `go test -race ./...` runs the rule suite on the fake and passes, and `ci-go.yml` runs on the PR.
- [ ] Unit: the tests named in the ACs, green on the fake.
- [ ] Live: `go test -race -run 'TestRules' -v ./internal/wallet/memstore/...` prints every rule subtest as PASS.
- [ ] Perf: metric is the wall time of `go test -race ./...`. Baseline: none on trunk, so record the first number. Fails above 60 s on a GitHub-hosted runner.

Acceptance criteria

- **AC1.** Given a student with 1,000 satang, when they transfer 1,500 satang, then the core returns `ErrInsufficientFunds`, and balances, the ledger entry count and the idempotency record count are unchanged. Proof: test `TestRules/InsufficientFunds_NoWrites` on the fake.
- **AC2.** Given a successful transfer with key K, when the same student sends the same payload with K again, then the core returns the same `transaction_id` and `balance` with `Replayed: true` and moves no money. Proof: test `TestRules/Idempotency_Replay`.
- **AC3.** Given a successful request with key K, when the same student sends a different amount, counterparty or operation with K, including a transfer to oneself and an amount of 0, then the core returns `ErrIdempotencyConflict` and moves no money. Proof: test `TestRules/Idempotency_Conflict`.
- **AC4.** Given student A used key K, when student B uses K, then B's request runs on its own. Proof: test `TestRules/Idempotency_ScopedPerUser`.
- **AC5.** Given a transfer whose credit fails after the debit, when `FailCredit` wraps the store, then the core returns the error, and balances, entries and records are unchanged, and a retry with the same key runs fresh. Proof: test `TestRules/ForcedCreditFailure_RollsBack` on the fake.
- **AC6.** Given the seeded accounts, when 500 seeded random operations run (top ups, transfers, payments, replays, conflicts, insufficient funds, forced credit failures), then after each one every account's balance equals the sum of its ledger entries. Proof: test `TestRules/RandomOperations_LedgerBalanced`, and `CheckLedger` in `t.Cleanup` of every rule test.
- **AC7.** Given fresh keys, when commands run with amounts `0`, `-1` and `MaxAmount+1`, a transfer to oneself, a transfer to a merchant, a payment to a student, an unknown payee, and a merchant id as the caller, then the core returns `ErrInvalidAmount`, `ErrSelfTransfer`, `ErrNotFound`, `ErrNotFound`, `ErrNotFound` and `ErrUnauthenticated` respectively. Proof: table test `TestRules/Validation`.
- **AC8.** Given ids and keys holding NUL, a `0xff` byte, or 300 bytes, when they are used as the caller, the counterparty or the key, then the core returns `ErrUnauthenticated`, `ErrNotFound` or `ErrInvalidRequest`, and the hostile value is never passed to any store method. Proof: test `TestRules/HostileInputs`.
- **AC9.** Given a student with 120 ledger entries, when history is read in pages of 50 by following the returned cursor, then all 120 entries come back once each, newest first, and the last page returns no cursor. Proof: test `TestRules/History_Paging`.
- **AC10.** Given the PR, when CI runs, then `ci-go.yml` on `ubuntu-latest` runs `gofmt -l`, `go vet`, `golangci-lint` v2 and `go test -race ./...`, and all pass. Proof: command `gh pr checks <n>` and the job log.

## P2. Web foundation: shell, Home, History, Settings

- [ ] Depends on: P0.
- [ ] Files: see the table.
- [ ] The one change: the Vite React TypeScript app with routing, bottom navigation, the API client, money formatting, the shared `ConfirmStep`, Home, History and the Settings placeholder, tested against MSW mocks of the brief's contract, with web CI.
- [ ] Result you see: `npm run dev` with MSW shows Home with `฿ 12,450.00` and recent activity at 375×812.
- [ ] Unit: the tests named in the ACs, green in Vitest.
- [ ] Live: UI walk at 375×812 on `npm run dev` with the MSW browser worker. Pass when Home, History and Settings render and every bottom-navigation tab reaches its screen. The real-API walk follows in P4.
- [ ] Perf: metric is the gzip size of the production JavaScript bundle printed by `npm run build`. Baseline: none on trunk, so record it. Fails above 250 KB.

Acceptance criteria

- **AC1.** Given satang values `1245000`, `0`, `5`, `-150000` and `100000000`, when `formatBaht` formats them, then it returns `฿ 12,450.00`, `฿ 0.00`, `฿ 0.05`, `-฿ 1,500.00` and `฿ 1,000,000.00`, and `parseBahtInput` turns `"12.5"` into `1250` and rejects `"1.234"`, `"-1"` and `"abc"`. Proof: test `money.test.ts`.
- **AC2.** Given the API returns a balance of 1,245,000 satang and three history items, when Home renders, then the region "ยอดเงินคงเหลือ" shows `฿ 12,450.00`, four quick-action buttons are named เติมเงิน, โอนเงิน, สแกนจ่าย and รายการ, and "รายการล่าสุด" lists at most 5 entries. Proof: test `Home.test.tsx` and UI walk screenshot `01-home-loaded.png`.
- **AC3.** Given history items of each type, when History renders, then each row shows its Thai label (เติมเงิน, รับเงิน, โอนเงิน, จ่ายเงิน, จ่ายบิล), the counterparty name (none for a top up), a signed amount in green for money in and red for money out, and a Bangkok time. Proof: test `History.test.tsx` and UI walk screenshot `02-history-loaded.png`.
- **AC3b.** Given 120 history items behind the mock API, when the user opens History and presses "ดูเพิ่มเติม" until it disappears, then all 120 rows show once, in pages of 50, by following `next_before`. Proof: test `History.test.tsx` (paging case).
- **AC4.** Given the app, when the user presses each bottom-navigation button (หน้าหลัก, สแกนจ่าย, รายการ, ตั้งค่า), then the matching screen shows. Proof: test `App.test.tsx` and GIF `ac4-bottom-nav.gif`.
- **AC5.** Given `?as=stu-002` in the URL, when the app calls the API, then every request carries `X-User-ID: stu-002`, and without it the header is `stu-001`. Proof: test `client.test.ts`.
- **AC6.** Given a `ConfirmStep` whose request fails with a network error, when the user presses confirm, then retries, then double clicks, then every request carries the same `Idempotency-Key`, the button is disabled while a request is in flight, and a newly opened confirm step uses a new key. Proof: test `ConfirmStep.test.tsx`.
- **AC7.** Given an API error body `{"error":"insufficient_funds"}`, when a screen shows the error, then it reads "ยอดเงินไม่เพียงพอ", and each code in the brief's error table has a Thai message. Proof: test `errors.test.ts`.
- **AC8.** Given the PR, when CI runs, then `ci-web.yml` runs `npm run lint` (with `jsx-a11y`), `npm run typecheck`, `npm test` and `npm run build`, and all pass. Proof: command `gh pr checks <n>`.

## P3. PostgreSQL adapter, concurrency and rollback proofs

- [ ] Depends on: P1.
- [ ] Files: see the table.
- [ ] The one change: `pgstore` with embedded migrations and seeding, the shared rule suite run against real PostgreSQL, and the PostgreSQL-only concurrency and rollback tests, with a PostgreSQL service in Go CI.
- [ ] Operator step: ask the operator to add `DB_HOST=localhost` and `DB_PORT=5432` to `.env.example` by hand, because agents cannot edit `.env*` files.
- [ ] Result you see: `scripts/test-pg.sh` runs every rule test on PostgreSQL and passes.
- [ ] Unit: the tests named in the ACs, green against real PostgreSQL in CI with `CW_REQUIRE_PG=1`.
- [ ] Live: `scripts/test-pg.sh -run 'TestPG_|TestRules' -v` against a fresh `postgres:16-alpine` prints every test as PASS, and the job log in CI shows no skipped PostgreSQL test.
- [ ] Perf: metric is the run time of `TestPG_ConcurrentDebits_NeverNegative`. Baseline: the arena prototype's 50-debit run on the same machine. Fails above 5 s.

Acceptance criteria

- **AC1.** Given real PostgreSQL, when `storetest.Run` runs every rule test from P1 against `pgstore`, then all pass, including `InsufficientFunds_NoWrites`, the three idempotency tests, `RandomOperations_LedgerBalanced`, `Validation`, `HostileInputs` and `History_Paging`. Proof: test `TestPGStore_Rules`.
- **AC2.** Given a student with 10,000 satang, when 50 concurrent debits of 700 satang run, then exactly 14 succeed, 36 return `ErrInsufficientFunds`, no request returns any other error, and the final balance is 200 and never negative. Proof: test `TestPG_ConcurrentDebits_NeverNegative`.
- **AC3.** Given two students, when 100 transfers run concurrently in opposite directions, then all succeed with 0 deadlocks (`40P01`). Proof: test `TestPG_OppositeTransfers_NoDeadlock`.
- **AC4.** Given 20 concurrent requests with the same key and payload, when they run, then money moves once (2 entries, 1 record) and all 20 return the same body. Proof: test `TestPG_SameKeyConcurrent_MovesOnce`.
- **AC5.** Given `FailCredit` wrapping `pgstore`, when a transfer's credit fails after its debit, then balances, entries and records in PostgreSQL are unchanged, and a retry with the same key runs fresh. Proof: test `TestPGStore_Rules/ForcedCreditFailure_RollsBack`.
- **AC6.** Given a database after the random-operations test, when the two invariant queries run, then no account's balance differs from the sum of its entries, and every transfer or payment has exactly two legs summing to 0. Proof: test `TestPG_LedgerInvariantQueries`.
- **AC7.** Given an empty database, when migrations and seeding run twice, then the seven seeded accounts exist once each with balance 0, and seeding after a top up keeps the balance. Proof: test `TestPG_SeedIdempotent`.
- **AC8.** Given CI, when `CW_REQUIRE_PG=1` and the database is unreachable, then the PostgreSQL tests fail instead of skipping. Proof: test `TestRequirePG_FailsWhenUnreachable` and the CI log.

## P4. HTTP API and the runnable Compose stack

- [ ] Depends on: P2, P3.
- [ ] Files: see the table.
- [ ] The one change: `httpapi` with the exact contract, `cmd/api` wiring, Dockerfiles, the three-service Compose stack, `scripts/stack.sh`, `scripts/smoke.sh`, and `ci-stack.yml`.
- [ ] Result you see: `docker compose up` starts the database, API and web app, and the React Home shows the real balance.
- [ ] Unit: the tests named in the ACs, on `memstore` through `httptest`, plus one end-to-end test against PostgreSQL.
- [ ] Live: on the owner's stack, `curl` each endpoint in the brief's contract and check each response against the contract. Then UI walk at 375×812: Home and History against the real API after a top up by `curl`. Pass when the balance on Home equals `GET /wallets/me`.
- [ ] Perf: metric is the p95 latency of 200 sequential `POST /topups` on the owner's stack, measured with `curl -w '%{time_total}'`. Baseline: none on trunk, so record it. Fails above 50 ms.

Acceptance criteria

- **AC1.** Given the stack, when the client calls `GET /healthz`, `GET /wallets/me`, `GET /transactions?limit=20` and `GET /directory` as `stu-001`, then each returns `200` with exactly the fields in the brief (and `design.md` section 6 for `/directory` and `next_before`), `currency` is `THB`, history is newest first, a top up has `"counterparty": null`, and following `before=<next_before>` walks the full list. Proof: test `TestAPI_Reads`.
- **AC2.** Given each money-moving endpoint, when it succeeds, then it returns `201 {"transaction_id","balance"}`, and replaying the same key and payload returns the same status and a byte-identical body with no money moved. Proof: test `TestAPI_MoneyMoving_SuccessAndReplay`.
- **AC3.** Given the brief's error table, when the client sends a malformed body, a valid body followed by trailing bytes or a second JSON value, the amounts `0`, `-5`, `1.5`, `1e3`, `"100"` and `100000001`, no `Idempotency-Key`, a key with a `0xff` byte, no, an unknown, a non-UTF-8 or a merchant `X-User-ID`, an unknown payee, a reused key with a new payload, too little money, and a transfer to oneself, then each returns the status and `{"error": "<code>"}` in the table and never `500`. Proof: table test `TestAPI_Errors`, run once on `memstore` and once on `pgstore`.
- **AC3b.** Given the router, when the client calls an unknown path or a known path with the wrong method, then the response is `404 {"error":"not_found"}` or `405 {"error":"method_not_allowed"}` with an `Allow` header. Proof: test `TestAPI_RouterErrors`.
- **AC4.** Given the HTTP layer, when the code is reviewed, then handlers only parse and map errors and hold no money rule. Proof: `ac-verifier` diff audit, and `go list -deps ./internal/httpapi` shows no import of `pgstore` or `memstore`.
- **AC5.** Given the repository, when `docker compose up -d --build --wait` runs, then `db`, `api` and `web` are healthy, `scripts/smoke.sh` passes, and `http://localhost:3000/api/healthz` reaches the API through nginx. Proof: `ci-stack.yml` job log and the owner's `commands.log`.
- **AC6.** Given a top up of 50,000 satang by `curl` as `stu-001`, when the user opens Home and History on the stack at 375×812, then Home shows `฿ 500.00` and History shows the top up. Proof: GIF `ac6-home-real-api.gif`.
- **AC7.** Given two owner stacks, when `scripts/stack.sh cw-a 58081 53001 up` and `scripts/stack.sh cw-b 58082 53002 up` run, then both stacks are healthy at once, neither publishes a database port, and neither uses 8080 or 3000. Proof: command output and `docker compose -p cw-a ps` in `commands.log`.

## P5. Top up and Transfer screens

- [ ] Depends on: P4.
- [ ] Files: see the table.
- [ ] The one change: the Top up and Transfer screens on the shared `ConfirmStep`.
- [ ] Result you see: a student tops up and transfers in the browser, and Home updates.
- [ ] Unit: the tests named in the ACs, green in Vitest.
- [ ] Live: UI walk at 375×812 on the owner's stack. Top up 500 baht as `stu-001`, transfer 150 baht to Demo Student B, then open `?as=stu-002` in a second tab. Pass when B's Home shows `฿ 150.00` and a รับเงิน entry.
- [ ] Perf: metric is the production bundle gzip size. Baseline: measured on `main` at P4 first. Fails above the baseline plus 20 KB.

Acceptance criteria

- **AC1.** Given Top up, when the user picks 100, 500 or 1,000 baht or types a custom amount and confirms, then the app sends `POST /topups` with the amount in satang and shows the new balance. Proof: test `TopUp.test.tsx` and GIF `ac1-topup.gif`.
- **AC2.** Given Transfer, when it opens, then the recipient list shows the other two students from `/directory` and not the current user or any merchant or biller. Proof: test `Transfer.test.tsx`.
- **AC3.** Given a transfer of 150 baht to Demo Student B, when the user confirms, then the app sends `POST /transfers` with `{"to_user_id":"stu-002","amount":15000}` and shows the new balance, and Home and History update. Proof: test `Transfer.test.tsx` and GIF `ac3-transfer.gif`.
- **AC4.** Given a balance below the amount, when the user confirms a transfer, then the screen shows "ยอดเงินไม่เพียงพอ" and the balance is unchanged. Proof: test `Transfer.test.tsx` and GIF `ac4-insufficient-funds.gif`.
- **AC5.** Given the confirm step, when the user double clicks confirm, then exactly one money movement happens on the real API and the history shows one entry. Proof: GIF `ac5-double-tap.gif` plus `GET /transactions` output in `commands.log`.
- **AC6.** Given the amount field, when the user types `0`, `abc`, `1.234` or more than 1,000,000 baht, then confirm stays disabled with a Thai hint. Proof: test `TopUp.test.tsx` and `Transfer.test.tsx`.

## P6. Scan to pay screen with bill payments

- [ ] Depends on: P4.
- [ ] Files: see the table.
- [ ] The one change: `parseQr` and the Scan to pay screen with a paste field and a list of demo QR codes for both merchants and both billers.
- [ ] Result you see: a student pays the canteen and the water bill, and History shows จ่ายเงิน and จ่ายบิล.
- [ ] Unit: the tests named in the ACs, green in Vitest.
- [ ] Live: UI walk at 375×812 on the owner's stack. Pay `mer-canteen` 45 baht from a picked QR, then pay `bill-water` from a pasted QR without an amount. Pass when History shows both with the right labels and amounts.
- [ ] Perf: metric is the production bundle gzip size. Baseline: measured on `main` at P4 first. Fails above the baseline plus 20 KB.

Acceptance criteria

- **AC1.** Given `wallet://pay?payee=mer-canteen&amount=4500`, `wallet://pay?payee=bill-water`, `wallet://pay?amount=1`, `wallet://pay?payee=x&amount=1.5` and `https://pay?payee=x`, when `parseQr` reads them, then it returns `{payee:"mer-canteen",amount:4500}`, `{payee:"bill-water"}`, and an error for each of the other three. Proof: test `qr.test.ts`.
- **AC2.** Given a picked QR with an amount, when the confirm step shows, then the payee name and the amount are shown, the amount is locked, and confirming sends `POST /payments` with `{"payee_id":"mer-canteen","amount":4500}`. Proof: test `Scan.test.tsx` and GIF `ac2-pay-merchant.gif`.
- **AC3.** Given a pasted biller QR without an amount, when the user types 300 baht and confirms, then the app pays `bill-water` 30,000 satang and History shows จ่ายบิล. Proof: test `Scan.test.tsx` and GIF `ac3-pay-bill.gif`.
- **AC4.** Given a malformed QR or an unknown payee, when the user submits it, then the screen shows a Thai error and sends no payment. Proof: test `Scan.test.tsx`.
- **AC5.** Given a balance below the amount, when the user confirms a payment, then the screen shows "ยอดเงินไม่เพียงพอ" and nothing is paid. Proof: test `Scan.test.tsx` and screenshot `03-scan-insufficient.png`.

## P7. Deploy workflow on the self-hosted runner

- [ ] Depends on: P4. Merges last.
- [ ] Files: see the table.
- [ ] The one change: `deploy.yml` on `push` to `main` and `workflow_dispatch`, on `[self-hosted, campus-wallet-demo]`, running Compose project `campus-wallet-deploy` and smoke tests, plus the runbook in `docs/deploy.md`.
- [ ] Result you see: after the human merge, the deploy job runs and the app answers on 8080 and 3000.
- [ ] Unit: `actionlint` on the workflow passes.
- [ ] Live: the first real deploy happens only after the human merge, so the owner proves the steps with `workflow_dispatch`-equivalent local runs of the same commands on a scratch project name and ports. `/cw-release` checks the real deploy.
- [ ] Perf: metric is the deploy job duration. Baseline: none, so record the first run. Fails above 10 minutes.

Acceptance criteria

- **AC1.** Given `deploy.yml`, when it is linted, then `actionlint` passes, the triggers are only `push` to `main` and `workflow_dispatch`, the job runs on `[self-hosted, campus-wallet-demo]`, and no workflow with a `pull_request` trigger uses the self-hosted runner. Proof: command `actionlint` and `grep -n 'runs-on' .github/workflows/*.yml` in `commands.log`.
- **AC2.** Given the workflow, when it is read, then it copies `$HOME/.config/campus-wallet-demo/.env.local` into the checkout, and no secret appears in any workflow file or repository secret. Proof: `ac-verifier` diff audit and `gh secret list` output.
- **AC3.** Given the deploy steps run on the runner host with project `cw-deploy-rehearsal` and scratch ports, when they finish, then the stack is healthy and `scripts/smoke.sh` passes, and the stack is removed after. Proof: command output in `commands.log`.
- **AC4.** Given `docs/deploy.md`, when the operator reads it, then it lists the trigger, the host config path, the Compose project, the ports, how to read the logs and how to roll back to the previous commit. Proof: the operator's read in the human verification comment.

---

## Traceability

| Brief rule | PR | ACs |
|---|---|---|
| 1. Insufficient funds cancel, nothing written | P1, P3, P4, P5, P6 | P1 AC1, P3 AC1, P4 AC3, P5 AC4, P6 AC5 |
| 2. Idempotency: replay, conflict, per user | P1, P3, P4, P2, P5 | P1 AC2–AC4, P3 AC1, P3 AC4, P4 AC2–AC3, P2 AC6, P5 AC5 |
| 3. Concurrent debits never negative or doubled | P3 | P3 AC2, P3 AC3, P3 AC4 |
| 4. Atomic movement and rollback on credit failure | P1, P3 | P1 AC5, P3 AC5 |
| 4. Balance equals the sum of ledger entries | P1, P3 | P1 AC6, P3 AC1, P3 AC6 |
| Positive amounts, no self transfer, own wallet only | P1, P4, P5 | P1 AC7, P4 AC3, P5 AC6 |
| HTTP contract | P4 | P4 AC1–AC3, P4 AC3b |
| Same answer on both adapters, never 500 for bad input | P1, P3, P4 | P1 AC8, P3 AC1, P4 AC3 |
| History is the full list | P1, P3, P4, P2 | P1 AC9, P3 AC1, P4 AC1, P2 AC3b |
| Screens in the brief | P2, P4, P5, P6 | P2 AC2–AC4, P4 AC6, P5 AC1–AC3, P6 AC2–AC3 |
| `docker compose up` starts everything | P4 | P4 AC5, P4 AC7 |
| Checks pass locally and in CI | P1, P2, P3, P4 | P1 AC10, P2 AC8, P3 AC8, P4 AC5 |
| Deploy on the self-hosted runner | P7 | P7 AC1–AC3 |

## Review-gated set

Every PR waits for a human merge. P2, P5 and P6 change interactions, so the operator walks their GIFs before the human verification comment.

## Risks

- **The safety plugin and `scripts/stack.sh`.** The script names the host's `.env.local` path inside its body, so no agent command line holds it. If the plugin still blocks the script, the owner stops and asks the operator. Nobody copies the file.
- **Long stack.** Seven PRs means six restacks. P3 can stack on P1, and P4 can stack on P3, so wave 2 and wave 3 do not wait on a merge.
- **API contract drift.** P2 builds against MSW mocks of the contract before P4 exists. P4 AC6 walks Home and History against the real API. P4 may edit `web/src/api/**` to fix a mismatch, and it is alone in wave 3, so no other PR touches those files at the same time.
- **Plain `docker compose up` and the deployed stack.** Both use 8080 and 3000 on the demo machine. The brief's done check runs while the deployed stack is down, or in CI (`ci-stack.yml`).

## What stays unproven

- The first real deploy runs only after the human merges P7. P7 proves the steps on a scratch project, and `/cw-release` checks the real one.
- Scanning is simulated by paste or pick. No camera path exists to prove.
- The concurrency tests prove one API process against one database. Several API replicas are out of scope.
- Perf limits are first measurements on one laptop and one runner, not load tests.
