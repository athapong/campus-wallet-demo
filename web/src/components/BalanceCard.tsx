import { useId } from 'react'
import { formatBaht, type Satang } from '../lib/money'

type Props = { balance: Satang | null; loading: boolean }

export function BalanceCard({ balance, loading }: Props) {
  const titleId = useId()
  return (
    <section className="balance-card" aria-labelledby={titleId}>
      <h2 id={titleId}>ยอดเงินคงเหลือ</h2>
      {loading ? (
        <p className="balance-status">กำลังโหลด…</p>
      ) : (
        balance !== null && <p className="balance-amount">{formatBaht(balance)}</p>
      )}
    </section>
  )
}
