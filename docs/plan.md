# Campus Wallet MVP: build plan

Status: Gate 1 approved by the operator ("go") on 2026-11-27. Design contract: [design.md](design.md). Scope: [brief.md](brief.md).

**What changes.** An empty starter (PostgreSQL only) becomes the full MVP: a Go API whose single money core proves the brief's four rules against real PostgreSQL, a Thai mobile-first React app covering every screen, one `docker compose up` for all three services, pull-request CI on GitHub-hosted runners, and a deploy workflow for the self-hosted runner that only a human merge triggers.

**Execution playbook.** `.claude/skills/pstack-skill/playbooks/autopilot-stack.md` (the operator lands every PR). Never Autopilot-full, never Shipping. Each PR has one owner: a separate Claude Code sub-session in its own worktree and branch, on this session's model and effort, using the Feature playbook, tests first, verified on the real app, opened as a draft PR, never merged. This session coordinates: it starts each owner when its dependencies are verified, reviews every diff, runs an independent verification per PR, and babysits CI.

**After "go".** Create one Jira Story per PR in project CEA (only CEA). The Story key replaces the `P<n>` id in branch names, PR titles and commit trailers.

## PRs in landing order

| Id | Jira | PR | Base branch | Depends on | Slot |
|---|---|---|---|---|---|
| P1 | CEA-15 | Scaffold, Compose, CI | `main` | none | 1 |
| P2 | CEA-16 | Money core, schema, seed, rule tests | P1 | P1 | 2 |
| P3 | CEA-17 | HTTP API | P2 | P2 | 3 |
| P4 | CEA-18 | Deploy workflow | P1 | P1 | 4 |
| P5 | CEA-19 | Web foundation | P1 | P1 | 5 |
| P6 | CEA-20 | Home and History screens | P5 | P5; live check needs P3 | 6 |
| P7 | CEA-21 | Top-up and Transfer screens | P5 | P5; live check needs P3 | 7 |
| P8 | CEA-22 | Scan-to-pay and Bills screens | P5 | P5; live check needs P3 | 8 |

## Dependency graph

```
main
 └─ P1 scaffold ─────────────┬─ P2 core ── P3 http api ......(live API for P6-P8)
                             ├─ P4 deploy                   :
                             └─ P5 web foundation ─┬─ P6 home+history
                                                   ├─ P7 topup+transfer
                                                   └─ P8 scan+bills
```

- P1 blocks everything. It runs alone.
- After P1 is verified: P2, P4 and P5 start together (three sessions). Their files are disjoint.
- After P2: P3. After P5: P6, P7 and P8 start together. Their files are disjoint (one screen file per route, routes registered once in P5).
- P6, P7 and P8 build and unit-test against the contract as soon as P5 is verified. Their live check waits for P3: the owner runs the API from P3's branch in a separate detached worktree on its own slot, and points the Vite dev proxy at it. Web PR diffs stay free of API code.
- Peak concurrency: four owner sessions (P3 with P6, P7, P8).
- Stacked PRs rebase onto their parent when the parent's head changes. If the operator merges P1 early, P2, P4 and P5 rebase onto `main`.

Review-gated set (PRs that change an interaction; the operator reviews the UI before merge): P5, P6, P7, P8. Every PR waits for the human merge (Gate 2) regardless.

## Rules every owner follows

- CLAUDE.md first. Draft PR. Never merge, never force-push, never push to `main`. No `.env` file; never read, print or commit `.env.local`; new variables go to `.env.example` with placeholders.
- Tests first. Never weaken or delete an assertion. Report exact command output, failures included.
- Local stack only through `scripts/dev-stack.sh <slot>` (own Compose project and ports). Never touch project `campus-wallet-deploy` or ports 3000, 8080, 5432.
- Before opening the PR: `gofmt`, `go vet`, `golangci-lint run ./...` (in `api/`), `go test -race ./...`, and for web `npm run lint`, `npm run typecheck`, `npm test`, `npm run build`, as the PR touches them.
- Stay inside the PR's file list. A needed change outside it goes back to the coordinator.

---

## P1. Scaffold, Compose, CI

- [ ] Depends on: nothing. Base `main`.
- [ ] Files: `api/go.mod`, `api/go.sum`, `api/cmd/api/main.go`, `api/internal/httpapi/server.go`, `api/internal/httpapi/server_test.go`, `api/Dockerfile`, `api/.golangci.yml`, `web/package.json`, `web/package-lock.json`, `web/index.html`, `web/vite.config.ts`, `web/tsconfig*.json`, `web/eslint.config.js`, `web/src/main.tsx`, `web/src/App.tsx`, `web/src/App.test.tsx`, `web/Dockerfile`, `web/nginx.conf`, `docker-compose.yml`, `.env.example`, `scripts/dev-stack.sh`, `scripts/smoke/00-health.sh`, `.github/workflows/ci.yml`, `CLAUDE.md` (commands section only), `README.md`, `docs/design.md`, `docs/plan.md`.
- [ ] Change: the skeleton every later PR builds on. API connects a pgx pool from `POSTGRES_*` plus `DB_HOST`/`DB_PORT` and serves `GET /healthz` (200 when the pool pings). Web is a Vite React TypeScript app that renders one placeholder page. Compose runs db, api and web with parameterized ports. CI has the `go`, `web` and `stack` jobs. CLAUDE.md lists the build, test and lint commands.
- [ ] Result: `docker compose up -d --build --wait` brings up three healthy services. `curl localhost:8080/healthz` gives 200 and `curl localhost:3000/` serves the app. The draft PR's CI shows three green jobs.
- [ ] Unit: `server_test.go` asserts `/healthz` returns 200 with a live pool and 503 without; `App.test.tsx` renders the placeholder.
- [ ] Live: `scripts/dev-stack.sh 1 up`, then `curl -fsS localhost:28001/healthz` and `curl -fsS localhost:23001/` both exit 0; `scripts/dev-stack.sh 1 down` leaves no `cw-1` containers. A second slot started at the same time does not collide.
- [ ] Perf: n/a. No request path does work yet.

## P2. Money core, schema, seed, rule tests

- [ ] Depends on: P1. Base P1's branch.
- [ ] Files: `api/migrations/0001_init.sql`, `api/migrations/embed.go`, `api/internal/wallet/core.go`, `api/internal/wallet/pg.go`, `api/internal/wallet/migrate.go`, `api/internal/wallet/*_test.go`, `api/cmd/api/main.go` (wire migrate and seed), `api/go.mod`, `api/go.sum`.
- [ ] Change: design.md section 4 and 5 exactly. Three tables, the safety-net triggers, idempotent seed, `ParseAmount`, `Fingerprint`, pure `Plan`, `Service` with `Authenticate`, `Execute`, `Wallet`, `History`, `Accounts`.
- [ ] Result: the four brief rules are proven by tests against real PostgreSQL 16. The API starts, migrates and seeds; restarting it changes nothing.
- [ ] Unit: every test listed in design.md section 5 passes with `go test -race ./...`. Each concurrency test runs 20 times in a row green (`-count=20 -run 'Concurrent|SameKey|Opposite'`). Mutation check: switching to REPEATABLE READ makes `TestConcurrentDebitsNeverOverdraw` fail, and removing the actor lock entirely makes it fail too. Switching `FOR NO KEY UPDATE` to `FOR UPDATE` is expected to make `TestOppositeTransfersNoDeadlock` fail with 40P01 (foreign-key KEY SHARE on the payee). The owner shows each run in the PR, then reverts. If the `FOR UPDATE` run does not deadlock, the owner reports that output as is; `FOR NO KEY UPDATE` stays because it is correct either way.
- [ ] Live: `scripts/dev-stack.sh 2 up` twice in a row; `psql` against slot 2 shows 8 accounts and 0 ledger entries both times.
- [ ] Perf: metric is `Execute` latency for a payment from a wallet with 10,000 prior entries. Probe: a Go benchmark seeding 10,000 entries. No trunk baseline exists (new code), so the bar is absolute: p95 under 20 ms on the demo machine. Fails above 20 ms.

## P3. HTTP API

- [ ] Depends on: P2. Base P2's branch.
- [ ] Files: `api/internal/httpapi/*.go`, `api/internal/httpapi/*_test.go`, `api/cmd/api/main.go` (mount routes), `scripts/smoke/10-api.sh`.
- [ ] Change: design.md section 6. Every brief route plus `GET /accounts`, auth middleware, strict decoding, the error table.
- [ ] Result: every request in the brief's contract works exactly as written on the running API.
- [ ] Unit: `httptest` against real Postgres, one case per row of the brief's error table and per success shape, plus a replay returning a byte-identical body and status, and `limit` edge cases (absent, 0, 101, `abc`).
- [ ] Live: `scripts/dev-stack.sh 3 up`, then `API_URL=http://localhost:28003 scripts/smoke/10-api.sh` walks top-up 50000, transfer 15000 to stu-002, payment 4500 to mer-canteen, replay of the payment, conflicting replay (409), overdraw (422), self transfer (422), unknown payee (404), missing key (400), missing user (401), and checks balances `30500`, `15000`, `4500` plus history types and signs. Exit 0.
- [ ] Perf: metric is p95 of `POST /payments`, 50 concurrent clients paying `mer-canteen` from three funded students for 10 s. Probe: a small Go load program under `api/internal/httpapi/loadtest_test.go` behind a build tag. Bar: p95 under 100 ms, zero 5xx. Fails otherwise.

## P4. Deploy workflow

- [ ] Depends on: P1. Base P1's branch.
- [ ] Files: `.github/workflows/deploy.yml`, `scripts/deploy.sh`, `docs/deploy.md`.
- [ ] Change: design.md section 9 deploy half. `scripts/deploy.sh` takes the project name and ports from the environment, with defaults `campus-wallet-deploy`, 8080, 3000, and runs the smoke scripts at the end.
- [ ] Result: after a human merge to `main`, the self-hosted runner brings the stack up as `campus-wallet-deploy` on 8080 and 3000. No secret appears in any workflow file.
- [ ] Unit: `actionlint` on both workflows is clean; `shellcheck scripts/*.sh scripts/smoke/*.sh` is clean.
- [ ] Live: with a temporary config file the owner creates in its own scratch directory, `COMPOSE_PROJECT_NAME=cw-4-verify API_HOST_PORT=28004 WEB_HOST_PORT=23004 DB_HOST_PORT=25404 ENV_SOURCE=<scratch file> scripts/deploy.sh` exits 0 and smoke passes; a second run is a no-op redeploy that also exits 0; then the owner tears down `cw-4-verify`. The owner never runs it with project `campus-wallet-deploy` and never triggers the workflow.
- [ ] Perf: n/a. Deploy time is not a product surface.

## P5. Web foundation

- [ ] Depends on: P1. Base P1's branch.
- [ ] Files: `web/src/lib/{money,qr,api,labels,session,useMoneyCommand}.ts(x)` and their tests, `web/src/App.tsx` (router with every route), `web/src/screens/{Home,TopUp,Transfer,Scan,Bills,History,Settings}.tsx` (placeholders except Settings), `web/src/components/{BottomNav,AppShell,AmountInput,ErrorBanner}.tsx`, `web/src/styles/*.css`, `web/package.json`, `web/package-lock.json`, `web/vite.config.ts` (dev proxy).
- [ ] Change: design.md section 7 shared library, app shell, bottom navigation, the ตั้งค่า placeholder, and one placeholder file per screen so P6 to P8 never edit `App.tsx`.
- [ ] Result: the app shell renders at phone width with working bottom navigation; every route resolves.
- [ ] Unit: `formatBaht(1245000)` is `฿ 12,450.00`, `formatSigned(-4500)` is `−฿ 45.00`, `parseBahtInput` table (`"12.5"` 1250, `"0.01"` 1, `"12.345"`, `"0"`, `"-1"`, `"abc"` rejected); `parseQr` table (with amount, without amount, wrong scheme, missing payee, `amount=1.5`); `labels` table for all six labels; `useMoneyCommand` keeps the key across a retry of the same payload and changes it after success and after an edit; `api` client sends `X-User-ID` and maps `insufficient_funds` to its Thai message.
- [ ] Live: `npm run dev` at 375 x 812 in the browser pane: bottom nav moves between หน้าหลัก, สแกนจ่าย, รายการ, ตั้งค่า; back button works; no console errors. Screenshot in the PR.
- [ ] Perf: metric is the production bundle size. Probe: `npm run build` output. Bar: under 200 KB gzipped JS. Fails above.

## P6. Home and History screens

- [ ] Depends on: P5. Base P5's branch. Live check needs P3.
- [ ] Files: `web/src/screens/Home.tsx`, `web/src/screens/History.tsx`, `web/src/components/{UserSwitcher,BalanceCard,QuickActions,BillsCard,TxRow,TxList}.tsx`, their tests.
- [ ] Change: หน้าหลัก with the switcher over all seven accounts, the balance card, four quick actions, the จ่ายบิล card linking `/bills`, and รายการล่าสุด (latest 5). รายการ with the full list. Loading, empty and error states.
- [ ] Result: switching account changes the balance and the lists; each row shows the Thai label, counterparty, signed colored amount and time.
- [ ] Unit: `TxRow` renders `+฿ 1,500.00` green for `transfer_in` and `−฿ 45.00` red for a biller payment labelled จ่ายบิล; `Home` shows `฿ 0.00` and an empty state for a fresh account.
- [ ] Live: API from P3 on slot 6. Through `curl` seed: stu-001 tops up ฿500, transfers ฿150 to stu-002, pays ฿45 to bill-water. The browser at 375 x 812 shows `฿ 305.00` and three rows (จ่ายบิล −฿ 45.00, โอนเงิน −฿ 150.00, เติมเงิน +฿ 500.00). Switch to stu-002: `฿ 150.00` with รับเงิน. Switch to bill-water: `฿ 45.00` with รับชำระ. Screenshots in the PR.
- [ ] Perf: n/a. Two GETs per screen at demo scale.

## P7. Top-up and Transfer screens

- [ ] Depends on: P5. Base P5's branch. Live check needs P3.
- [ ] Files: `web/src/screens/TopUp.tsx`, `web/src/screens/Transfer.tsx`, `web/src/components/{RecipientPicker,PresetAmounts,ResultSheet}.tsx`, their tests.
- [ ] Change: เติมเงิน with presets and a custom amount; โอนเงิน with a picker of the other users and an amount. Both use `useMoneyCommand`, show the Thai error for each code, and show the new balance on success.
- [ ] Result: a top-up and a transfer move money once, even on a double tap or a retried request.
- [ ] Unit: submitting twice while in flight sends one request; a 422 `insufficient_funds` shows "ยอดเงินไม่เพียงพอ"; the recipient picker hides the current user.
- [ ] Live: API from P3 on slot 7. As stu-001: top up ฿1,000, then transfer ฿250 to stu-002; Home shows `฿ 750.00`. Transfer ฿5,000 shows the insufficient-funds message and the balance stays `฿ 750.00`. Throttle the network in the browser pane, double-tap transfer: exactly one transfer row appears in history. Screenshots in the PR.
- [ ] Perf: n/a.

## P8. Scan-to-pay and Bills screens

- [ ] Depends on: P5. Base P5's branch. Live check needs P3.
- [ ] Files: `web/src/screens/Scan.tsx`, `web/src/screens/Bills.tsx`, `web/src/components/{QrChips,PayConfirm,BillerList}.tsx`, their tests.
- [ ] Change: สแกนจ่าย with a paste box, chips holding demo QR strings for the two merchants and two billers, a confirm sheet, and an amount input when the QR has none. จ่ายบิล lists the billers and pays one. Both call `POST /payments` through `useMoneyCommand`.
- [ ] Result: a pasted or picked QR pays the right payee the right amount once.
- [ ] Unit: a pasted `wallet://pay?payee=mer-canteen&amount=4500` shows โรงอาหารกลาง (demo) and `฿ 45.00`; a QR without amount asks for one; a malformed QR shows an error and sends nothing; an unknown payee (404) shows its Thai message.
- [ ] Live: API from P3 on slot 8. As stu-001 with ฿500: paste the canteen QR with amount 4500, confirm; pick the ค่าน้ำ chip (no amount), enter ฿120, confirm; open จ่ายบิล, pay ค่าไฟ ฿80. Home shows `฿ 255.00` and history shows จ่ายเงิน −฿ 45.00, จ่ายบิล −฿ 120.00, จ่ายบิล −฿ 80.00. Switch to mer-canteen: `฿ 45.00`. Screenshots in the PR.
- [ ] Perf: n/a.

---

## Coordinator verification after each PR

For every PR, independent of the owner's report: read the full diff; rerun its unit commands in a fresh checkout of its head; rerun its live scenario on a separate slot (`9`); confirm CI is green on the current head; check the file list against this plan. A PR is handed to the operator only when unit, live and perf boxes are checked by the coordinator's own run.

## Final system check (after P1 to P8 are all verified)

On a scratch branch that merges every PR head locally (never pushed): `scripts/dev-stack.sh 9 up`, run every smoke script, then walk the full demo in the browser pane at phone width (switch user, top up, transfer, scan, pay a bill, read history as payer and payee). Report the result with the PR list. Nothing is merged by an agent.

## Evidence gathered before Gate 1

Throwaway probes against PostgreSQL 16.16 and this machine's toolchain (no repo changes):
- Same-key insert under READ COMMITTED: the second request waits on the first transaction; it sees the row after a commit and owns the key after a rollback.
- Opposite transfers locking rows in arbitrary order deadlocked in 5 of 5 rounds (40P01). One sorted lock query: 0 of 20.
- 20 concurrent debits of 10 from 100 with a row lock: exactly 10 commit, balance 0, ledger reconciles, in 5 of 5 rounds. Without the lock, 20 commit and the ledger no longer matches.
- testcontainers-go v0.45 starts `postgres:16-alpine` in about 1.3 s with no extra environment; Ryuk cleans up and uses a random host port.
- Node 24 parses `wallet://pay?...` with `host === "pay"`; `Number` and `parseInt` are unsafe for amounts.

## Environment issue (worked around, no repo change)

`proxy.golang.org` fails on this machine for `github.com/klauspost/compress@v1.18.7` (a testcontainers-go dependency): first `403 Forbidden`, on retry `stream error: stream ID 1; INTERNAL_ERROR`. `GOPROXY=direct go mod download github.com/klauspost/compress@v1.18.7` succeeded, and the module now resolves from the shared module cache that every worktree on this machine uses. No `replace` is needed. If another module hits the same proxy error, an owner retries that one module with `GOPROXY=direct` and reports it. GitHub-hosted CI is not affected.

## What stays unproven at Gate 1

- The claim that `FOR UPDATE` on the actor alone deadlocks opposite transfers through foreign-key KEY SHARE locks was checked by reading, not by a run. P2's mutation check runs it.
- The deploy workflow cannot be exercised end to end before a human merges to `main`; P4 proves the script on another project and ports only.
- `testcontainers-go` on GitHub's `ubuntu-latest` is assumed from its documentation; the first P1 or P2 CI run proves it.
- Perf bars are absolute, not relative, because no trunk baseline exists for new endpoints.
