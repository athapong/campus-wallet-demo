import type { Satang } from './api/types.ts';

export const MAX_AMOUNT = 100_000_000 as Satang;

const grouping = new Intl.NumberFormat('en-US');
const bahtInput = /^(\d+)(?:\.(\d{1,2}))?$/;

export function formatBaht(satang: Satang): string {
  const sign = satang < 0 ? '-' : '';
  const abs = Math.abs(satang);
  const baht = grouping.format(Math.trunc(abs / 100));
  const rest = String(abs % 100).padStart(2, '0');
  return `${sign}฿ ${baht}.${rest}`;
}

export function formatSignedBaht(satang: Satang): string {
  return satang > 0 ? `+${formatBaht(satang)}` : formatBaht(satang);
}

export function parseBahtInput(input: string): Satang | null {
  const match = bahtInput.exec(input);
  if (!match) return null;
  const [, baht = '', fraction = ''] = match;
  const satang = Number(baht) * 100 + Number(fraction.padEnd(2, '0'));
  return Number.isSafeInteger(satang) ? (satang as Satang) : null;
}
