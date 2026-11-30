import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it, vi } from 'vitest';
import { getWallet, postTopup, postTransfer } from '../api/client.ts';
import { useWallet } from '../api/queries.ts';
import type { IdempotencyKey, Satang } from '../api/types.ts';
import { db } from '../mocks/db.ts';
import { renderWithProviders } from '../test/render.tsx';
import { recordRequests, server } from '../test/server.ts';
import { ConfirmStep } from './ConfirmStep.tsx';

const topUp500 = (key: IdempotencyKey) => postTopup(key, { amount: 50000 as Satang });

const keysOf = (requests: Request[]) => requests.map((r) => r.headers.get('Idempotency-Key'));

function TopUpStep({ onDone = () => {} }: { onDone?: () => void }) {
  return (
    <ConfirmStep title="ยืนยันการเติมเงิน" submit={topUp500} onDone={onDone} onCancel={() => {}}>
      <p>เติมเงิน ฿ 500.00</p>
    </ConfirmStep>
  );
}

describe('ConfirmStep', () => {
  it('reuses one Idempotency-Key across retries and a double click, disabled while in flight', async () => {
    let calls = 0;
    let release = () => {};
    const held = new Promise<void>((resolve) => (release = resolve));
    server.use(
      http.post('*/api/topups', async () => {
        calls += 1;
        if (calls <= 2) return HttpResponse.error();
        await held;
        return HttpResponse.json({ transaction_id: 'tx-9', balance: 50000 }, { status: 201 });
      }),
    );
    const topups = recordRequests('/api/topups');
    const onDone = vi.fn();
    const user = userEvent.setup();
    renderWithProviders(<TopUpStep onDone={onDone} />);
    const confirm = screen.getByRole('button', { name: 'ยืนยัน' });

    await user.click(confirm);
    expect(await screen.findByRole('alert')).toHaveTextContent('เชื่อมต่อไม่ได้');

    await user.click(confirm);
    await waitFor(() => expect(topups).toHaveLength(2));
    expect(await screen.findByRole('alert')).toHaveTextContent('เชื่อมต่อไม่ได้');

    await user.dblClick(confirm);
    await waitFor(() => expect(topups).toHaveLength(3));
    expect(confirm).toBeDisabled();

    release();
    await waitFor(() => expect(onDone).toHaveBeenCalledWith({ transactionId: 'tx-9', balance: 50000 }));
    expect(topups).toHaveLength(3);
    expect(new Set(keysOf(topups)).size).toBe(1);
    expect(keysOf(topups)[0]).toMatch(/^[0-9a-f-]{36}$/);
  });

  it('uses a new key for a newly opened confirm step', async () => {
    const topups = recordRequests('/api/topups');
    const user = userEvent.setup();

    const first = renderWithProviders(<TopUpStep />);
    await user.click(screen.getByRole('button', { name: 'ยืนยัน' }));
    await waitFor(() => expect(topups).toHaveLength(1));
    first.unmount();

    renderWithProviders(<TopUpStep />);
    await user.click(screen.getByRole('button', { name: 'ยืนยัน' }));
    await waitFor(() => expect(topups).toHaveLength(2));

    expect(keysOf(topups)[0]).not.toBe(keysOf(topups)[1]);
  });

  it('sends the payload the step opened with, even if the caller passes a new one', async () => {
    const topups = recordRequests('/api/topups');
    const user = userEvent.setup();
    const step = (amount: number) => (
      <ConfirmStep
        title="ยืนยันการเติมเงิน"
        submit={(key) => postTopup(key, { amount: amount as Satang })}
        onDone={() => {}}
        onCancel={() => {}}
      >
        <p>เติมเงิน</p>
      </ConfirmStep>
    );
    const { rerender } = renderWithProviders(step(50000));
    rerender(step(99900));

    await user.click(screen.getByRole('button', { name: 'ยืนยัน' }));

    await waitFor(() => expect(topups).toHaveLength(1));
    expect((await getWallet()).balance).toBe(50000);
  });

  it('shows the Thai message for insufficient_funds', async () => {
    db.seed('stu-001', { balance: 100 });
    const user = userEvent.setup();
    renderWithProviders(
      <ConfirmStep
        title="ยืนยันการโอนเงิน"
        submit={(key) => postTransfer(key, { toUserId: 'stu-002', amount: 150000 as Satang })}
        onDone={() => {}}
        onCancel={() => {}}
      >
        <p>โอนเงิน ฿ 1,500.00</p>
      </ConfirmStep>,
    );

    await user.click(screen.getByRole('button', { name: 'ยืนยัน' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('ยอดเงินไม่เพียงพอ');
  });

  it('refreshes the balance after success', async () => {
    function Balance() {
      const wallet = useWallet();
      return <output aria-label="balance">{wallet.data?.balance}</output>;
    }
    const user = userEvent.setup();
    renderWithProviders(
      <>
        <Balance />
        <TopUpStep />
      </>,
    );
    await waitFor(() => expect(screen.getByLabelText('balance')).toHaveTextContent('0'));

    await user.click(screen.getByRole('button', { name: 'ยืนยัน' }));

    await waitFor(() => expect(screen.getByLabelText('balance')).toHaveTextContent('50000'));
  });

  it('calls onCancel from the cancel button', async () => {
    const onCancel = vi.fn();
    const user = userEvent.setup();
    renderWithProviders(
      <ConfirmStep title="ยืนยัน" submit={topUp500} onDone={() => {}} onCancel={onCancel}>
        <p>x</p>
      </ConfirmStep>,
    );

    await user.click(screen.getByRole('button', { name: 'ยกเลิก' }));

    expect(onCancel).toHaveBeenCalledOnce();
  });
});
