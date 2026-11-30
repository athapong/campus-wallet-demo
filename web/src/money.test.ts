import { describe, expect, it } from 'vitest';
import { formatBaht, formatSignedBaht, parseBahtInput } from './money.ts';
import type { Satang } from './api/types.ts';

const s = (n: number) => n as Satang;

describe('formatBaht', () => {
  it.each([
    [1245000, '฿ 12,450.00'],
    [0, '฿ 0.00'],
    [5, '฿ 0.05'],
    [-150000, '-฿ 1,500.00'],
    [100000000, '฿ 1,000,000.00'],
    [-5, '-฿ 0.05'],
    [123456789, '฿ 1,234,567.89'],
  ])('formats %i satang as %s', (satang, expected) => {
    expect(formatBaht(s(satang))).toBe(expected);
  });
});

describe('formatSignedBaht', () => {
  it('prefixes money in with + and money out with -', () => {
    expect(formatSignedBaht(s(50000))).toBe('+฿ 500.00');
    expect(formatSignedBaht(s(-4500))).toBe('-฿ 45.00');
  });
});

describe('parseBahtInput', () => {
  it.each([
    ['12.5', 1250],
    ['12', 1200],
    ['12.05', 1205],
    ['0.01', 1],
    ['1000000', 100000000],
  ])('parses %s as %i satang', (input, expected) => {
    expect(parseBahtInput(input)).toBe(expected);
  });

  it.each(['1.234', '-1', 'abc', '', '1,000', '1.', '.5', '1e3', ' 12', '99999999999999999'])(
    'rejects %j',
    (input) => {
      expect(parseBahtInput(input)).toBeNull();
    },
  );
});
