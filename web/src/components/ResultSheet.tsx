import { Link } from 'react-router'
import { formatBaht, type Satang } from '../lib/money'

type Props = {
  title: string
  amount: Satang
  balance: Satang
  againLabel: string
  onAgain: () => void
}

export function ResultSheet({ title, amount, balance, againLabel, onAgain }: Props) {
  return (
    <div className="card mf-result" aria-live="polite">
      <h2>{title}</h2>
      <p className="mf-result-amount">{formatBaht(amount)}</p>
      <dl className="mf-summary">
        <dt>ยอดเงินคงเหลือ</dt>
        <dd>{formatBaht(balance)}</dd>
      </dl>
      <div className="mf-actions">
        <Link to="/" className="mf-button-primary">
          กลับหน้าหลัก
        </Link>
        <button type="button" className="mf-button-secondary" onClick={onAgain}>
          {againLabel}
        </button>
      </div>
    </div>
  )
}
