import type { Transaction, TransactionType } from './api/types.ts';

const labels: Record<TransactionType, string> = {
  topup: 'เติมเงิน',
  transfer_in: 'รับเงิน',
  transfer_out: 'โอนเงิน',
  payment: 'จ่ายเงิน',
};

// A payment to a biller is a bill payment (จ่ายบิล); every other label comes from the type.
export function transactionLabel(t: Transaction): string {
  return t.type === 'payment' && t.counterparty?.kind === 'biller' ? 'จ่ายบิล' : labels[t.type];
}

const timeZone = 'Asia/Bangkok';
const dayKey = new Intl.DateTimeFormat('en-CA', { timeZone, year: 'numeric', month: '2-digit', day: '2-digit' });
const clock = new Intl.DateTimeFormat('en-GB', { timeZone, hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });
const date = new Intl.DateTimeFormat('th-TH-u-ca-gregory', {
  timeZone,
  day: 'numeric',
  month: 'short',
  year: 'numeric',
});

// Bangkok time: "10:24" for today, "26 พ.ย. 2026 22:30" for an older entry.
export function formatTime(iso: string, now: Date = new Date()): string {
  const at = new Date(iso);
  const time = clock.format(at);
  return dayKey.format(at) === dayKey.format(now) ? time : `${date.format(at)} ${time}`;
}
