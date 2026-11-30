import { describe, expect, it } from 'vitest';
import { server } from '../test/server.ts';
import { getTransactions, getWallet } from './client.ts';

function recordUserHeaders(): (string | null)[] {
  const seen: (string | null)[] = [];
  server.events.on('request:start', ({ request }) => {
    seen.push(request.headers.get('X-User-ID'));
  });
  return seen;
}

describe('X-User-ID', () => {
  it('sends X-User-ID from ?as= on every request', async () => {
    window.history.replaceState(null, '', '/?as=stu-002');
    const seen = recordUserHeaders();

    const wallet = await getWallet();
    await getTransactions({ limit: 5 });

    expect(wallet.userId).toBe('stu-002');
    expect(seen).toEqual(['stu-002', 'stu-002']);
  });

  it('defaults to stu-001 without ?as=', async () => {
    const seen = recordUserHeaders();

    const wallet = await getWallet();

    expect(wallet.userId).toBe('stu-001');
    expect(seen).toEqual(['stu-001']);
  });

  it('keeps ?as= for the tab after navigation', async () => {
    window.history.replaceState(null, '', '/?as=stu-003');
    await getWallet();
    window.history.replaceState(null, '', '/history');
    const seen = recordUserHeaders();

    await getWallet();

    expect(seen).toEqual(['stu-003']);
  });

  it('ignores a malformed ?as= and uses the default user', async () => {
    window.history.replaceState(null, '', '/?as=STU%00');
    const seen = recordUserHeaders();

    await getWallet();

    expect(seen).toEqual(['stu-001']);
  });
});
