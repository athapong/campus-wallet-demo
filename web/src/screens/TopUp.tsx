import { useState } from 'react'
import { AmountInput } from '../components/AmountInput'
import { ErrorBanner } from '../components/ErrorBanner'
import { PresetAmounts } from '../components/PresetAmounts'
import { ResultSheet } from '../components/ResultSheet'
import type { MoneyCommand } from '../lib/api'
import { formatBaht, parseBahtInput, satang, type Satang } from '../lib/money'
import { useMoneyCommand } from '../lib/useMoneyCommand'
import '../styles/money-forms.css'

type TopUpCommand = Extract<MoneyCommand, { kind: 'topup' }>
type Step = { name: 'form' } | { name: 'review'; command: TopUpCommand }

const PRESETS = [satang(10000), satang(50000), satang(100000)]

function bahtText(amount: Satang): string {
  const digits = String(amount).padStart(3, '0')
  const whole = digits.slice(0, -2)
  const fraction = digits.slice(-2)
  return fraction === '00' ? whole : `${whole}.${fraction}`
}

export default function TopUp() {
  const { submit, state, inFlight, reset } = useMoneyCommand()
  const [step, setStep] = useState<Step>({ name: 'form' })
  const [rawAmount, setRawAmount] = useState('')
  const parsed = parseBahtInput(rawAmount)

  function review() {
    if (!parsed.ok) return
    setStep({ name: 'review', command: { kind: 'topup', amount: parsed.value } })
  }

  function edit() {
    reset()
    setStep({ name: 'form' })
  }

  function again() {
    reset()
    setRawAmount('')
    setStep({ name: 'form' })
  }

  if (step.name === 'review' && state.status === 'success') {
    return (
      <section className="screen money-form">
        <h1>เติมเงิน</h1>
        <ResultSheet
          title="เติมเงินสำเร็จ"
          amount={step.command.amount}
          balance={state.result.balance}
          againLabel="เติมเงินอีกครั้ง"
          onAgain={again}
        />
      </section>
    )
  }

  if (step.name === 'review') {
    const confirm = () => void submit(step.command)
    return (
      <section className="screen money-form">
        <h1>เติมเงิน</h1>
        <div className="card mf-review">
          <dl className="mf-summary">
            <dt>รายการ</dt>
            <dd>เติมเงิน</dd>
            <dt>จำนวนเงิน</dt>
            <dd className="mf-review-amount">{formatBaht(step.command.amount)}</dd>
          </dl>
        </div>
        <ErrorBanner error={state.status === 'error' ? state.error : null} onRetry={confirm} />
        <div className="mf-actions">
          <button type="button" className="mf-button-primary" disabled={inFlight} onClick={confirm}>
            ยืนยันเติมเงิน
          </button>
          <button type="button" className="mf-button-secondary" disabled={inFlight} onClick={edit}>
            แก้ไข
          </button>
        </div>
      </section>
    )
  }

  return (
    <section className="screen money-form">
      <h1>เติมเงิน</h1>
      <form
        className="mf-form"
        onSubmit={(e) => {
          e.preventDefault()
          review()
        }}
      >
        <PresetAmounts
          amounts={PRESETS}
          selected={parsed.ok ? parsed.value : null}
          onSelect={(amount) => setRawAmount(bahtText(amount))}
        />
        <AmountInput label="จำนวนเงิน" value={rawAmount} onChange={(raw) => setRawAmount(raw)} />
        <button type="submit" className="mf-button-primary" disabled={!parsed.ok}>
          ถัดไป
        </button>
      </form>
    </section>
  )
}
