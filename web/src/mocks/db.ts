// In-memory stand-in for the Go API, shaped exactly like the wire contract in docs/brief.md.
// Tests and `npm run dev:mock` share it. It is a test double, not the source of any rule.

import type { AccountKind, TransactionType } from '../api/types.ts';
import { MAX_AMOUNT } from '../money.ts';

export type WireAccount = { id: string; kind: AccountKind; name: string };

export type WireTransaction = {
  id: string;
  type: TransactionType;
  amount: number;
  counterparty: WireAccount | null;
  created_at: string;
};

export type MockResponse = { status: number; body: unknown; replayed?: boolean };

type Operation = 'topup' | 'transfer' | 'payment';

export const accounts: readonly WireAccount[] = [
  { id: 'stu-001', kind: 'user', name: 'Demo Student A' },
  { id: 'stu-002', kind: 'user', name: 'Demo Student B' },
  { id: 'stu-003', kind: 'user', name: 'Demo Student C' },
  { id: 'mer-canteen', kind: 'merchant', name: 'โรงอาหารกลาง (demo)' },
  { id: 'mer-bookstore', kind: 'merchant', name: 'ร้านหนังสือ (demo)' },
  { id: 'bill-water', kind: 'biller', name: 'ค่าน้ำ (demo)' },
  { id: 'bill-electric', kind: 'biller', name: 'ค่าไฟ (demo)' },
];

export const fail = (status: number, error: string): MockResponse => ({ status, body: { error } });

export function findAccount(id: string): WireAccount | undefined {
  return accounts.find((a) => a.id === id);
}

class MockDb {
  private balances = new Map<string, number>();
  private history = new Map<string, WireTransaction[]>(); // newest first
  private records = new Map<string, { fingerprint: string; response: MockResponse }>();
  private nextId = 1;

  reset(): void {
    this.balances.clear();
    this.history.clear();
    this.records.clear();
    this.nextId = 1;
  }

  // Test setup: give a user a balance and a history (newest first), without ledger checks.
  seed(userId: string, state: { balance?: number; history?: WireTransaction[] }): void {
    if (state.balance !== undefined) this.balances.set(userId, state.balance);
    if (state.history) this.history.set(userId, [...state.history]);
  }

  // The caller from X-User-ID: only seeded students sign in.
  authenticate(id: string | null): WireAccount | null {
    const account = id === null ? undefined : findAccount(id);
    return account?.kind === 'user' ? account : null;
  }

  wallet(userId: string) {
    return { user_id: userId, balance: this.balance(userId), currency: 'THB' };
  }

  directory(userId: string) {
    return { items: accounts.filter((a) => a.id !== userId) };
  }

  // The cursor is the id of the last item on the page, opaque to the client.
  page(userId: string, limit: number, before: string | null): MockResponse {
    const all = this.history.get(userId) ?? [];
    let start = 0;
    if (before !== null) {
      const index = all.findIndex((t) => t.id === before);
      if (index < 0) return fail(400, 'invalid_request');
      start = index + 1;
    }
    const items = all.slice(start, start + limit);
    const last = items.at(-1);
    const more = start + limit < all.length;
    return { status: 200, body: { items, next_before: more && last ? last.id : null } };
  }

  move(userId: string, key: string, op: Operation, counterpartyId: string | null, amount: number): MockResponse {
    const recordKey = `${userId}\u0000${key}`;
    const fingerprint = `${op}|${counterpartyId ?? ''}|${amount}`;
    const record = this.records.get(recordKey);
    if (record) {
      return record.fingerprint === fingerprint
        ? { ...record.response, replayed: true }
        : fail(409, 'idempotency_conflict');
    }

    if (amount <= 0 || amount > MAX_AMOUNT) return fail(400, 'invalid_amount');
    if (counterpartyId === userId) return fail(422, 'self_transfer');
    const counterparty = counterpartyId === null ? null : findAccount(counterpartyId);
    if (counterparty === undefined) return fail(404, 'not_found');
    if (op === 'transfer' && counterparty?.kind !== 'user') return fail(404, 'not_found');
    if (op === 'payment' && counterparty?.kind === 'user') return fail(404, 'not_found');
    if (op !== 'topup' && this.balance(userId) < amount) return fail(422, 'insufficient_funds');

    const id = `tx-${this.nextId++}`;
    const createdAt = new Date().toISOString();
    const payer = findAccount(userId) ?? null;
    if (op === 'topup') {
      this.post(userId, { id, type: 'topup', amount, counterparty: null, created_at: createdAt });
    } else {
      const [out, inn] =
        op === 'transfer' ? (['transfer_out', 'transfer_in'] as const) : (['payment', 'payment'] as const);
      this.post(userId, { id, type: out, amount: -amount, counterparty, created_at: createdAt });
      this.post(counterparty!.id, { id, type: inn, amount, counterparty: payer, created_at: createdAt });
    }

    const response: MockResponse = {
      status: 201,
      body: { transaction_id: id, balance: this.balance(userId) },
    };
    this.records.set(recordKey, { fingerprint, response });
    return response;
  }

  private balance(id: string): number {
    return this.balances.get(id) ?? 0;
  }

  private post(accountId: string, entry: WireTransaction): void {
    this.balances.set(accountId, this.balance(accountId) + entry.amount);
    this.history.set(accountId, [entry, ...(this.history.get(accountId) ?? [])]);
  }
}

export const db = new MockDb();
