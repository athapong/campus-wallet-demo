# Campus Wallet — product brief (MVP)

Demo sandbox for the CMU Roadshow talk. **Simulated funds only.** This is not a banking product, no real money moves, and every user, merchant and biller is synthetic.

## Goal

A mobile-first wallet app built with Flutter and served as a web build. A student can see their balance, top up (simulated), transfer to another student, pay a merchant or a bill by scanning a QR code (simulated), and see their transaction history.

## Screens

UI labels are Thai, as in the mockup.

- **หน้าหลัก (Home)**
  - Balance card "ยอดเงินคงเหลือ", formatted like `฿ 12,450.00`.
  - Four quick actions: เติมเงิน (top up), โอนเงิน (transfer), สแกนจ่าย (scan to pay), รายการ (history).
  - "รายการล่าสุด" (recent activity): each entry shows its kind (รับเงิน / โอนเงิน / จ่ายบิล / …), the counterparty, a signed amount (green +, red −) and the time.
- **โอนเงิน (Transfer)**: pick a recipient and an amount.
- **สแกนจ่าย (Scan to pay)**: scanning is simulated. The user pastes or picks a QR string.
- **รายการ (History)**: the full list.
- **ตั้งค่า (Settings)**: placeholder only.
- Bottom navigation: หน้าหลัก, สแกนจ่าย, รายการ, ตั้งค่า.

Bill payments ("จ่ายบิล") appear in history. How a user starts a bill payment in the UI is not specified yet.

## Rules the system must prove

1. **Insufficient funds cancel the operation.** Nothing is written.
2. **Duplicate commands are prevented.** Every request that moves money carries an idempotency key.
   - Same key and same payload: return the original result and move no money.
   - Same key and a different payload: reject the request.
   - Keys are scoped to the current user.
3. **Concurrent transactions are safe.** Concurrent debits never make a balance negative and are never applied twice.
4. **Balances are always correct.**
   - Every money movement is atomic: debit and credit happen together or not at all.
   - If the credit fails after the debit, the whole operation rolls back: no balance change, no ledger entry and no stored idempotency result. A test must force this failure and prove the rollback.
   - A wallet's balance always equals the sum of its ledger entries.

Also:

- Amounts are positive integers.
- A user cannot transfer to themselves.
- A user can only debit their own wallet.

## Money

- Amounts are integer **satang** (1 baht = 100 satang) in the API and the database. Never use floating point for money.
- The UI shows baht with two decimals.
- Currency is `THB`.

## Stack

- Backend: **Go**
- Frontend: **Flutter**, built for the web (`flutter build web`) and served as static files. Design it phone-first at 375×812.
- Database: **PostgreSQL**
- Everything runs with **Docker Compose**. `docker-compose.yml` already provides PostgreSQL.
- Local configuration and secrets (database password and so on) live in **`.env.local`**, which git ignores. `.env.example` lists every variable with a placeholder value, so add new variables there too. Do not use a `.env` file and never commit `.env.local`.
- API at `http://localhost:8080`, web app at `http://localhost:3000`.

## Architecture constraints

The backend uses ports and adapters, so the money rules live in one deep module with a small interface.

- **Driving side:** the HTTP handlers (and through them the Flutter app) call the core. Handlers parse and map errors only.
- **Core:** the money-movement use cases (top up, transfer, pay) own every rule above. The core defines its own output port, a store interface, including a transaction boundary shaped like `InTx(ctx, fn) error`.
- **Driven side:** two adapters implement the store port: an in-memory fake for fast unit tests, and a PostgreSQL adapter for the real app. Rule tests run against both, and the concurrency and rollback tests run against real PostgreSQL.

## Identity

Authentication is out of scope.

- The current user is identified by the HTTP header `X-User-ID`. A missing or unknown ID returns `401`.
- Seed these synthetic accounts on startup. Seeding must be idempotent, and every wallet starts at 0 satang.

| ID | Kind | Display name |
|---|---|---|
| `stu-001` | user | Demo Student A |
| `stu-002` | user | Demo Student B |
| `stu-003` | user | Demo Student C |
| `mer-canteen` | merchant | โรงอาหารกลาง (demo) |
| `mer-bookstore` | merchant | ร้านหนังสือ (demo) |
| `bill-water` | biller | ค่าน้ำ (demo) |
| `bill-electric` | biller | ค่าไฟ (demo) |

Merchants and billers have wallets too, so payments credit them.

## HTTP API (minimum contract)

All bodies are JSON and all amounts are integer satang. You may add endpoints and fields, but these must work exactly as written.

**Reads**

- `GET /healthz` returns `200`.
- `GET /wallets/me` returns `200 {"user_id": "stu-001", "balance": 125000, "currency": "THB"}`.
- `GET /transactions?limit=20` returns `200 {"items": [ ... ]}`, newest first. Each item has these fields:

```json
{
  "id": "…",
  "type": "topup | transfer_in | transfer_out | payment",
  "amount": -150000,
  "counterparty": {"id": "stu-002", "kind": "user | merchant | biller", "name": "Demo Student B"},
  "created_at": "2026-11-27T10:24:00Z"
}
```

`amount` is signed: positive for money in, negative for money out. A `payment` to a biller is shown as จ่ายบิล.

**Money-moving requests**

These all require an `Idempotency-Key` header.

- `POST /topups` with `{"amount": 50000}`
- `POST /transfers` with `{"to_user_id": "stu-002", "amount": 150000}`
- `POST /payments` with `{"payee_id": "mer-canteen", "amount": 4500}`. The payee may be a merchant or a biller.

Success returns `201 {"transaction_id": "…", "balance": <current user's new balance>}`. Replaying the same key with the same payload returns the same status and body.

QR strings have the form `wallet://pay?payee=<payee_id>&amount=<satang>`. The `amount` part is optional.

**Errors**

Errors return `{"error": "<code>"}`.

| Status | Code | When |
|---|---|---|
| 400 | `invalid_request` | malformed body |
| 400 | `invalid_amount` | amount is not a positive integer |
| 400 | `missing_idempotency_key` | money-moving request without the header |
| 401 | `unauthenticated` | missing or unknown `X-User-ID` |
| 404 | `not_found` | unknown recipient or payee |
| 409 | `idempotency_conflict` | same key, different payload |
| 422 | `insufficient_funds` | balance too low |
| 422 | `self_transfer` | recipient is the current user |

## Out of scope

Real payments or banking integrations, real authentication, KYC, notifications, multiple currencies, and any settings functionality.

## Definition of done

- `docker compose up` starts the database, API and web app.
- The four rules above are proven by automated tests, including the forced credit failure.
- `go test ./...`, `go test -race ./...`, `golangci-lint run ./...` and `flutter test` pass, locally and in CI.
- The Flutter web app covers the screens above against the real API.
