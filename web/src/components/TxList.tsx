import type { Transaction } from '../lib/api'
import { TxRow } from './TxRow'

export function TxList({ items }: { items: Transaction[] }) {
  if (items.length === 0) return <p className="muted tx-empty">ยังไม่มีรายการ</p>
  return (
    <ul className="tx-list card">
      {items.map((tx) => (
        <TxRow key={tx.id} tx={tx} />
      ))}
    </ul>
  )
}
