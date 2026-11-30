import { describe, expect, it } from 'vitest';
import { recordRequests } from '../test/server.ts';
import { getTransactions, getWallet } from './client.ts';

const users = (requests: Request[]) => requests.map((r) => r.headers.get('X-User-ID'));

describe('X-User-ID', () => {
  it('sends X-User-ID from ?as= on every request', async () => {
    window.history.replaceState(null, '', '/?as=stu-002');
    const seen = recordRequests();

    const wallet = await getWallet();
    await getTransactions({ limit: 5 });

    expect(wallet.userId).toBe('stu-002');
    expect(users(seen)).toEqual(['stu-002', 'stu-002']);
  });

  it('defaults to stu-001 without ?as=', async () => {
    const seen = recordRequests();

    const wallet = await getWallet();

    expect(wallet.userId).toBe('stu-001');
    expect(users(seen)).toEqual(['stu-001']);
  });

  it('keeps ?as= for the tab after navigation', async () => {
    window.history.replaceState(null, '', '/?as=stu-003');
    await getWallet();
    window.history.replaceState(null, '', '/history');
    const seen = recordRequests();

    await getWallet();

    expect(users(seen)).toEqual(['stu-003']);
  });

  it('ignores a malformed ?as= and uses the default user', async () => {
    window.history.replaceState(null, '', '/?as=STU%00');
    const seen = recordRequests();

    await getWallet();

    expect(users(seen)).toEqual(['stu-001']);
  });
});
