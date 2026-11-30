import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { db } from '../mocks/db.ts';
import { account, wireTx } from '../test/fixtures.ts';
import { renderWithProviders } from '../test/render.tsx';
import { server } from '../test/server.ts';
import { History } from './History.tsx';

describe('History', () => {
  beforeEach(() => {
    // Noon in Bangkok on 27 Nov 2026. Only Date is faked, so MSW and user-event keep real timers.
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-11-27T05:00:00Z'));
  });
  afterEach(() => vi.useRealTimers());

  it('labels each transaction type with its counterparty, signed amount and Bangkok time', async () => {
    db.seed('stu-001', {
      history: [
        wireTx({ type: 'topup', amount: 50000, created_at: '2026-11-27T03:24:00Z' }),
        wireTx({
          type: 'transfer_in',
          amount: 150000,
          counterparty: account('stu-002'),
          created_at: '2026-11-27T02:00:00Z',
        }),
        // 17:30 UTC on 26 Nov is 00:30 on 27 Nov in Bangkok, so it is today.
        wireTx({
          type: 'transfer_out',
          amount: -20000,
          counterparty: account('stu-003'),
          created_at: '2026-11-26T17:30:00Z',
        }),
        wireTx({
          type: 'payment',
          amount: -4500,
          counterparty: account('mer-canteen'),
          created_at: '2026-11-26T15:30:00Z',
        }),
        wireTx({
          type: 'payment',
          amount: -30000,
          counterparty: account('bill-water'),
          created_at: '2026-11-20T04:00:00Z',
        }),
      ],
    });

    renderWithProviders(<History />);

    const list = await screen.findByRole('list', { name: 'รายการ' });
    const rows = within(list).getAllByRole('listitem');
    const expected = [
      { label: 'เติมเงิน', party: null, amount: '+฿ 500.00', direction: 'in', time: '10:24' },
      { label: 'รับเงิน', party: 'Demo Student B', amount: '+฿ 1,500.00', direction: 'in', time: '09:00' },
      { label: 'โอนเงิน', party: 'Demo Student C', amount: '-฿ 200.00', direction: 'out', time: '00:30' },
      {
        label: 'จ่ายเงิน',
        party: 'โรงอาหารกลาง (demo)',
        amount: '-฿ 45.00',
        direction: 'out',
        time: '26 พ.ย. 2026 22:30',
      },
      { label: 'จ่ายบิล', party: 'ค่าน้ำ (demo)', amount: '-฿ 300.00', direction: 'out', time: '20 พ.ย. 2026 11:00' },
    ];
    expect(rows).toHaveLength(expected.length);
    expected.forEach((want, i) => {
      const row = within(rows[i]!);
      expect(row.getByText(want.label)).toBeInTheDocument();
      expect(row.getByText(want.amount)).toHaveAttribute('data-direction', want.direction);
      expect(row.getByText(want.time).tagName).toBe('TIME');
      if (want.party) expect(row.getByText(want.party)).toBeInTheDocument();
    });
    expect(rows[0]).toHaveTextContent(/^เติมเงิน\+฿ 500\.0010:24$/);
  });

  it('pages through 120 entries by next_before until ดูเพิ่มเติม disappears', async () => {
    // Amount i+1 satang makes every row unique: +฿ 1.20 is the newest, +฿ 0.01 the oldest.
    const history = Array.from({ length: 120 }, (_, i) => wireTx({ amount: 120 - i }));
    db.seed('stu-001', { history });
    const requests: URL[] = [];
    server.events.on('request:start', ({ request }) => {
      const url = new URL(request.url);
      if (url.pathname === '/api/transactions') requests.push(url);
    });
    const user = userEvent.setup();
    renderWithProviders(<History />);

    const list = await screen.findByRole('list', { name: 'รายการ' });
    expect(within(list).getAllByRole('listitem')).toHaveLength(50);

    await user.click(screen.getByRole('button', { name: 'ดูเพิ่มเติม' }));
    await waitFor(() => expect(within(list).getAllByRole('listitem')).toHaveLength(100));

    await user.click(screen.getByRole('button', { name: 'ดูเพิ่มเติม' }));
    await waitFor(() => expect(within(list).getAllByRole('listitem')).toHaveLength(120));
    expect(screen.queryByRole('button', { name: 'ดูเพิ่มเติม' })).not.toBeInTheDocument();

    const shown = within(list)
      .getAllByRole('listitem')
      .map((row) => row.querySelector('.tx-amount')?.textContent);
    const want = history.map((t) => `+฿ ${Math.floor(t.amount / 100)}.${String(t.amount % 100).padStart(2, '0')}`);
    expect(shown).toEqual(want);
    expect(requests.map((u) => [u.searchParams.get('limit'), u.searchParams.get('before')])).toEqual([
      ['50', null],
      ['50', history[49]!.id],
      ['50', history[99]!.id],
    ]);
  });
});
