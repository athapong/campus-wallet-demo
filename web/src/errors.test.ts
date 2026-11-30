import { describe, expect, it } from 'vitest';
import { getWallet, postTransfer } from './api/client.ts';
import { ApiError, type IdempotencyKey, type Satang } from './api/types.ts';
import { db } from './mocks/db.ts';
import { errorMessage } from './errors.ts';

// The error table in docs/brief.md.
const briefCodes = [
  'invalid_request',
  'invalid_amount',
  'missing_idempotency_key',
  'unauthenticated',
  'not_found',
  'idempotency_conflict',
  'insufficient_funds',
  'self_transfer',
];

const thai = /[฀-๿]/;

describe('errorMessage', () => {
  it('gives every error code in the brief its own Thai message', () => {
    const messages = briefCodes.map(errorMessage);
    for (const message of messages) expect(message).toMatch(thai);
    expect(new Set(messages).size).toBe(briefCodes.length);
  });

  it('reads ยอดเงินไม่เพียงพอ for insufficient_funds from the API', async () => {
    db.seed('stu-001', { balance: 100 });

    const error: unknown = await postTransfer('k-1' as IdempotencyKey, {
      toUserId: 'stu-002',
      amount: 150000 as Satang,
    }).catch((e: unknown) => e);

    expect(error).toBeInstanceOf(ApiError);
    expect(errorMessage((error as ApiError).code)).toBe('ยอดเงินไม่เพียงพอ');
  });

  it('has a Thai message for a network failure and a generic one for an unknown code', async () => {
    window.history.replaceState(null, '', '/?as=mer-canteen');
    const error = (await getWallet().catch((e: unknown) => e)) as ApiError;

    expect(error.code).toBe('unauthenticated');
    expect(errorMessage('network')).toMatch(thai);
    expect(errorMessage('something_new')).toMatch(thai);
    expect(errorMessage('something_new')).not.toBe(errorMessage('network'));
  });
});
