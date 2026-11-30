import { setupWorker } from 'msw/browser';
import { accounts, db, type WireTransaction } from './db.ts';
import { handlers } from './handlers.ts';

const hours = (h: number) => new Date(Date.now() - h * 3_600_000).toISOString();
const party = (id: string) => accounts.find((a) => a.id === id) ?? null;

// Demo data for the UI walk: stu-001 starts at ฿ 12,450.00 with enough history to page.
function seedDemo(): void {
  const recent: WireTransaction[] = [
    { id: 'demo-1', type: 'transfer_in', amount: 150000, counterparty: party('stu-002'), created_at: hours(1) },
    { id: 'demo-2', type: 'payment', amount: -4500, counterparty: party('mer-canteen'), created_at: hours(3) },
    { id: 'demo-3', type: 'payment', amount: -32000, counterparty: party('bill-electric'), created_at: hours(26) },
    { id: 'demo-4', type: 'topup', amount: 500000, counterparty: null, created_at: hours(28) },
    { id: 'demo-5', type: 'transfer_out', amount: -20000, counterparty: party('stu-003'), created_at: hours(50) },
    { id: 'demo-6', type: 'payment', amount: -8900, counterparty: party('mer-bookstore'), created_at: hours(75) },
  ];
  const older: WireTransaction[] = Array.from({ length: 54 }, (_, i) => ({
    id: `demo-old-${i + 1}`,
    type: 'payment',
    amount: -3500,
    counterparty: party('mer-canteen'),
    created_at: hours(96 + i * 12),
  }));
  db.seed('stu-001', { balance: 1245000, history: [...recent, ...older] });
  db.seed('stu-002', {
    balance: 300000,
    history: [
      { id: 'demo-1', type: 'transfer_out', amount: -150000, counterparty: party('stu-001'), created_at: hours(1) },
    ],
  });
}

export async function startMockApi(): Promise<void> {
  seedDemo();
  await setupWorker(...handlers).start({ onUnhandledFrame: 'bypass' });
}
