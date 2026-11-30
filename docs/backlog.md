# Campus Wallet backlog (round r3)

## Problem

A student needs a mobile-first web wallet, built with React, to see their balance, top up (simulated), transfer to another student, pay a merchant or a bill by scanning a QR code (simulated), and see their transaction history. Funds are simulated and every user, merchant and biller is synthetic. The system must prove four rules with automated tests. Insufficient funds cancel the operation. Duplicate commands are prevented by an idempotency key. Concurrent transactions are safe. Balances are always correct, including a rollback when the credit fails after the debit. Money is integer satang end to end, and the stack is Go, React and PostgreSQL under Docker Compose.

## Options

### Option A. Full brief MVP

Features: every screen in the brief (Home, Transfer, Scan to pay, History, Settings placeholder, bottom navigation), every endpoint in the API contract, CI, and the deploy job.

Candidate stories, one per PR, stacked in this order:

1. Money core with the store port, `InTx`, the in-memory fake, and the rule tests for top up, transfer and pay. CI runs Go lint, vet and race tests.
2. PostgreSQL adapter with migrations and idempotent seeding. The same rule tests run against real PostgreSQL, plus the concurrency test and the forced credit failure that proves rollback.
3. HTTP API with `X-User-ID`, `Idempotency-Key`, the error table, contract tests, and the API service in Compose.
4. React app shell with bottom navigation, Home (balance card, quick actions, recent activity) and History, against the real API. CI runs the web lint, type check and tests.
5. React Top up and Transfer flows with an idempotency key per submit.
6. React Scan to pay: paste or pick a QR string, merchant and bill payments, and the Settings placeholder.
7. Deploy workflow on the self-hosted runner and the full `docker compose up` stack. This PR merges last.

What it proves: all four rules at the core level against both adapters, and again at the HTTP level. Rule 3 and the rollback half of rule 4 run against real PostgreSQL. The UI shows each rule's outcome to the user (the insufficient funds message, a double tap that moves money once).

Risks: seven PRs is the longest stack, so restacking after each merge takes the most time. The UI PRs depend on the API contract staying fixed. The concurrency test can be flaky if it relies on timing instead of real parallel transactions.

Size: 7 PRs. This is the only option that meets the brief's definition of done.

### Option B. Rules and API first, minimal UI

Features: the full backend and API, a read-only React Home and History, CI and deploy. Top up, Transfer and Scan to pay exist only as API calls.

Candidate stories:

1. Money core, port, in-memory fake and rule tests, with Go CI.
2. PostgreSQL adapter, seeding, concurrency and rollback tests.
3. HTTP API and contract tests, with the API in Compose.
4. React Home and History, read only, with web CI.
5. Deploy workflow and the full stack.

What it proves: all four rules, fully, at the core and HTTP levels. The UI proves nothing about the rules because it cannot move money.

Risks: it misses the definition of done, which requires the React app to cover every screen. The demo audience sees the rules only in test output and curl, not in the app.

Size: 5 PRs.

### Option C. One vertical slice, top up and transfer

Features: top up and transfer end to end, from the core through the React app. Payments, Scan to pay and bill payments are left out.

Candidate stories:

1. Money core for top up and transfer, port, in-memory fake and rule tests, with Go CI.
2. PostgreSQL adapter, seeding, concurrency and rollback tests.
3. HTTP API for reads, `/topups` and `/transfers`, with contract tests.
4. React Home, Top up, Transfer and History, with web CI.
5. Deploy workflow and the full stack.

What it proves: all four rules, through transfer, in the core, the API and the UI.

Risks: it misses `POST /payments`, the Scan to pay screen and bill payments, so it fails the API contract and the definition of done. Adding payments later reopens the core.

Size: 5 PRs.

## Recommendation

Option A. It is the only option that meets the definition of done, and a payment is a transfer whose payee is a merchant or biller wallet, so payments add little on top of the transfer path that every option builds anyway.

## Open product questions

1. **How does a user start a bill payment?** Proposed answer: through Scan to pay. A biller has a QR string like any merchant (`wallet://pay?payee=bill-water`). The Scan to pay screen offers a paste field and a list of demo QR codes to pick, which includes both billers. The four Home quick actions stay as the brief lists them.
2. **How does the user pick a transfer recipient?** Proposed answer: from a list of the other seeded students, with the current user left out. The API adds `GET /directory`, which returns users, merchants and billers with their kind and display name. The brief allows added endpoints.
3. **Which user is the app signed in as, with no authentication?** Proposed answer: `stu-001` by default. A `?as=stu-002` query parameter switches the user for that browser tab, so the demo can show a transfer arriving in a second tab. Settings stays a placeholder.
4. **When a QR string carries an amount, can the user change it?** Proposed answer: no. The amount is filled in and locked. Without an amount, the user types one on the confirm screen.
5. **How does the UI make a submit idempotent?** Proposed answer: the form creates one UUID key when the user opens the confirm step and reuses it for every retry of that submit, so a double tap or a network retry moves money once. A new confirm step gets a new key.
6. **What does Top up offer?** Proposed answer: three preset amounts (100, 500 and 1,000 baht) and a custom amount field. The client sends satang.
7. **How much history does the History screen show?** Proposed answer: the newest 50 entries, with no pagination. `GET /transactions` defaults `limit` to 20 and caps it at 100.
8. **How are times shown?** Proposed answer: in Asia/Bangkok time. Entries from today show the time (`10:24`) and older entries show the date and time.

## Decision

The operator picked Option A, the full brief MVP in 7 stacked PRs, on 2026-11-30. The operator's words: "A. Full brief MVP (Recommended)". The open product questions above keep their proposed answers until `/cw-specify` confirms or changes them.
