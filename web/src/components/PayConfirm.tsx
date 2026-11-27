import { useId, useState } from 'react'
import type { Account } from '../lib/api'
import { formatBaht, parseBahtInput, type Satang } from '../lib/money'
import { useMoneyCommand } from '../lib/useMoneyCommand'
import { AmountInput } from './AmountInput'
import { ErrorBanner } from './ErrorBanner'

type Props = {
  payee: Account
  amount?: Satang
  onCancel: () => void
  onDone: () => void
}

export function PayConfirm({ payee, amount, onCancel, onDone }: Props) {
  const headingId = useId()
  const { submit, state, inFlight } = useMoneyCommand()
  const [raw, setRaw] = useState('')

  const parsed = parseBahtInput(raw)
  const value: Satang | null = amount ?? (parsed.ok ? parsed.value : null)

  function confirm() {
    if (value === null) return
    void submit({ kind: 'payment', payeeId: payee.id, amount: value })
  }

  return (
    <section aria-labelledby={headingId} className="card pay-sheet">
      <h2 id={headingId} className="pay-subheading">
        ยืนยันการจ่ายเงิน
      </h2>

      {state.status === 'success' ? (
        <div role="status" className="pay-result">
          <p className="pay-result-title">จ่ายเงินสำเร็จ</p>
          <p className="muted">จ่ายให้</p>
          <p className="pay-payee">{payee.name}</p>
          {value !== null && <p className="pay-amount">{formatBaht(value)}</p>}
          <p className="muted">ยอดเงินคงเหลือ</p>
          <p className="pay-balance">{formatBaht(state.result.balance)}</p>
          <button type="button" className="pay-button pay-button-primary" onClick={onDone}>
            เสร็จสิ้น
          </button>
        </div>
      ) : (
        <>
          <p className="muted">จ่ายให้</p>
          <p className="pay-payee">{payee.name}</p>
          {amount !== undefined ? (
            <p className="pay-amount">{formatBaht(amount)}</p>
          ) : (
            <AmountInput label="จำนวนเงิน" value={raw} onChange={(next) => setRaw(next)} disabled={inFlight} />
          )}
          {state.status === 'error' && <ErrorBanner error={state.error} />}
          <div className="pay-actions">
            <button type="button" className="pay-button" onClick={onCancel} disabled={inFlight}>
              ยกเลิก
            </button>
            <button
              type="button"
              className="pay-button pay-button-primary"
              onClick={confirm}
              disabled={inFlight || value === null}
            >
              ยืนยันจ่าย
            </button>
          </div>
        </>
      )}
    </section>
  )
}
