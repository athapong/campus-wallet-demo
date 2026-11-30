import type { Transaction } from '../api/types.ts';
import { formatSignedBaht } from '../money.ts';
import { formatTime, transactionLabel } from '../transactions.ts';

// One list for Home and History. labelledBy names the list after its heading.
export function TransactionList({ items, labelledBy }: { items: Transaction[]; labelledBy: string }) {
  if (items.length === 0) return <p className="empty">ยังไม่มีรายการ</p>;
  const now = new Date();
  return (
    <ul className="tx-list" aria-labelledby={labelledBy}>
      {items.map((t) => (
        <li key={t.id} className="tx">
          <div className="tx-main">
            <span className="tx-label">{transactionLabel(t)}</span>
            {t.counterparty && <span className="tx-party">{t.counterparty.name}</span>}
          </div>
          <div className="tx-side">
            <span className="tx-amount" data-direction={t.amount > 0 ? 'in' : 'out'}>
              {formatSignedBaht(t.amount)}
            </span>
            <time className="tx-time" dateTime={t.createdAt}>
              {formatTime(t.createdAt, now)}
            </time>
          </div>
        </li>
      ))}
    </ul>
  );
}
