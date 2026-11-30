import { findAccount, type WireAccount, type WireTransaction } from '../mocks/db.ts';

export function account(id: string): WireAccount {
  const found = findAccount(id);
  if (!found) throw new Error(`no seeded account ${id}`);
  return found;
}

let seq = 0;

export function wireTx(fields: Partial<WireTransaction> = {}): WireTransaction {
  seq += 1;
  return {
    id: `fx-${seq}`,
    type: 'topup',
    amount: 50000,
    counterparty: null,
    created_at: '2026-11-27T03:24:00Z',
    ...fields,
  };
}
