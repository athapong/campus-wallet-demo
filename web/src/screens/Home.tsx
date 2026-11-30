import { useId } from 'react';
import { useNavigate } from 'react-router';
import { useRecentTransactions, useWallet } from '../api/queries.ts';
import { LoadError } from '../components/LoadError.tsx';
import { TransactionList } from '../components/TransactionList.tsx';
import { formatBaht } from '../money.ts';

const quickActions = [
  { label: 'เติมเงิน', path: '/topup', icon: 'M12 5v14M5 12h14' },
  { label: 'โอนเงิน', path: '/transfer', icon: 'M5 12h13M13 6l6 6-6 6' },
  { label: 'สแกนจ่าย', path: '/scan', icon: 'M4 8V4h4M16 4h4v4M20 16v4h-4M8 20H4v-4M4 12h16' },
  { label: 'รายการ', path: '/history', icon: 'M8 6h12M8 12h12M8 18h12M4 6h.01M4 12h.01M4 18h.01' },
] as const;

export function Home() {
  const navigate = useNavigate();
  const wallet = useWallet();
  const recent = useRecentTransactions();
  const balanceId = useId();
  const recentId = useId();

  return (
    <>
      <h1 className="visually-hidden">หน้าหลัก</h1>
      <section className="balance-card" aria-labelledby={balanceId}>
        <h2 id={balanceId}>ยอดเงินคงเหลือ</h2>
        {wallet.isPending && <p className="balance">กำลังโหลด…</p>}
        {wallet.isError && <LoadError error={wallet.error} onRetry={() => void wallet.refetch()} />}
        {wallet.isSuccess && (
          <>
            <p className="balance">{formatBaht(wallet.data.balance)}</p>
            <p className="balance-owner">{wallet.data.userId}</p>
          </>
        )}
      </section>

      <div className="quick-actions" role="group" aria-label="ทางลัด">
        {quickActions.map((a) => (
          <button key={a.path} type="button" className="quick-action" onClick={() => void navigate(a.path)}>
            <svg aria-hidden="true" viewBox="0 0 24 24" width="24" height="24">
              <path d={a.icon} />
            </svg>
            {a.label}
          </button>
        ))}
      </div>

      <section className="panel">
        <h2 id={recentId}>รายการล่าสุด</h2>
        {recent.isPending && <p className="empty">กำลังโหลด…</p>}
        {recent.isError && <LoadError error={recent.error} onRetry={() => void recent.refetch()} />}
        {recent.isSuccess && <TransactionList items={recent.data.items} labelledBy={recentId} />}
      </section>
    </>
  );
}
