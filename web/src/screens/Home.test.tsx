import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { db } from '../mocks/db.ts';
import { account, wireTx } from '../test/fixtures.ts';
import { renderWithProviders } from '../test/render.tsx';
import { server } from '../test/server.ts';
import { Home } from './Home.tsx';

describe('Home', () => {
  it('shows the balance, four quick actions and three recent entries', async () => {
    db.seed('stu-001', {
      balance: 1245000,
      history: [
        wireTx({ type: 'transfer_in', amount: 150000, counterparty: account('stu-002') }),
        wireTx({ type: 'payment', amount: -4500, counterparty: account('mer-canteen') }),
        wireTx({ type: 'topup', amount: 50000 }),
      ],
    });

    renderWithProviders(<Home />);

    const balance = screen.getByRole('region', { name: 'ยอดเงินคงเหลือ' });
    expect(await within(balance).findByText('฿ 12,450.00')).toBeInTheDocument();
    const actions = within(screen.getByRole('group', { name: 'ทางลัด' })).getAllByRole('button');
    expect(actions.map((b) => b.textContent)).toEqual(['เติมเงิน', 'โอนเงิน', 'สแกนจ่าย', 'รายการ']);
    const recent = await screen.findByRole('list', { name: 'รายการล่าสุด' });
    expect(within(recent).getAllByRole('listitem')).toHaveLength(3);
    expect(within(recent).getByText('Demo Student B')).toBeInTheDocument();
  });

  it('lists at most 5 recent entries', async () => {
    db.seed('stu-001', { balance: 0, history: Array.from({ length: 7 }, () => wireTx()) });

    renderWithProviders(<Home />);

    const recent = await screen.findByRole('list', { name: 'รายการล่าสุด' });
    expect(within(recent).getAllByRole('listitem')).toHaveLength(5);
  });

  it('says there is no activity yet for a new wallet', async () => {
    renderWithProviders(<Home />);

    expect(await screen.findByText('ยังไม่มีรายการ')).toBeInTheDocument();
    expect(await screen.findByText('฿ 0.00')).toBeInTheDocument();
  });

  it('shows a Thai error and loads again on ลองใหม่', async () => {
    db.seed('stu-001', { balance: 1245000 });
    server.use(
      http.get('*/api/wallets/me', () => HttpResponse.json({ error: 'internal' }, { status: 500 }), { once: true }),
    );
    const user = userEvent.setup();
    renderWithProviders(<Home />);

    const balance = screen.getByRole('region', { name: 'ยอดเงินคงเหลือ' });
    expect(await within(balance).findByRole('alert')).toHaveTextContent('เกิดข้อผิดพลาด');
    await user.click(within(balance).getByRole('button', { name: 'ลองใหม่' }));

    await waitFor(() => expect(within(balance).getByText('฿ 12,450.00')).toBeInTheDocument());
  });
});
