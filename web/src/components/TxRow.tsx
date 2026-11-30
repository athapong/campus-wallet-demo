import type { Transaction } from '../lib/api'
import { txLabel } from '../lib/labels'
import { formatSigned } from '../lib/money'
import { formatDateTime } from '../lib/time'

function amountClass(amount: number): string | undefined {
  if (amount > 0) return 'tx-amount money-in'
  if (amount < 0) return 'tx-amount money-out'
  return 'tx-amount'
}

export function TxRow({ tx }: { tx: Transaction }) {
  return (
    <li className="tx-row">
      <div className="tx-main">
        <span className="tx-label">{txLabel(tx)}</span>
        <span className="tx-meta">
          {tx.counterparty && <span className="tx-party">{tx.counterparty.name}</span>}
          <time dateTime={tx.createdAt}>{formatDateTime(tx.createdAt)}</time>
        </span>
      </div>
      <span className={amountClass(tx.amount)}>{formatSigned(tx.amount)}</span>
    </li>
  )
}
