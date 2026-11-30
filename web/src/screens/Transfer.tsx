import { useEffect, useState } from 'react'
import { AmountInput } from '../components/AmountInput'
import { ErrorBanner } from '../components/ErrorBanner'
import { RecipientPicker } from '../components/RecipientPicker'
import { ResultSheet } from '../components/ResultSheet'
import { ApiError, type Account, type ApiClient, type MoneyCommand } from '../lib/api'
import { formatBaht, parseBahtInput } from '../lib/money'
import { useApi, useSession } from '../lib/session'
import { useMoneyCommand } from '../lib/useMoneyCommand'
import '../styles/money-forms.css'

type TransferCommand = Extract<MoneyCommand, { kind: 'transfer' }>
type Step = { name: 'form' } | { name: 'review'; command: TransferCommand; recipient: Account }

type AccountsOutcome = { ok: true; accounts: Account[] } | { ok: false; error: ApiError }
/** Tagged with the client and attempt it answers, so a stale or superseded load reads as loading. */
type AccountsLoad = { api: ApiClient; attempt: number; outcome: AccountsOutcome }

export default function Transfer() {
  const api = useApi()
  const { userId } = useSession()
  const { submit, state, inFlight, reset } = useMoneyCommand()
  const [step, setStep] = useState<Step>({ name: 'form' })
  const [rawAmount, setRawAmount] = useState('')
  const [recipientId, setRecipientId] = useState<string | null>(null)
  const [attempt, setAttempt] = useState(0)
  const [load, setLoad] = useState<AccountsLoad | null>(null)

  useEffect(() => {
    let ignore = false
    api.accounts().then(
      (accounts) => {
        if (!ignore) setLoad({ api, attempt, outcome: { ok: true, accounts } })
      },
      (err: unknown) => {
        const error = err instanceof ApiError ? err : new ApiError('internal', 0)
        if (!ignore) setLoad({ api, attempt, outcome: { ok: false, error } })
      },
    )
    return () => {
      ignore = true
    }
  }, [api, attempt])

  const outcome = load !== null && load.api === api && load.attempt === attempt ? load.outcome : null
  const accounts = outcome?.ok ? outcome.accounts : []
  const recipient = accounts.find((a) => a.id === recipientId && a.kind === 'user' && a.id !== userId)
  const parsed = parseBahtInput(rawAmount)

  function review() {
    if (!parsed.ok || recipient === undefined) return
    setStep({
      name: 'review',
      command: { kind: 'transfer', toUserId: recipient.id, amount: parsed.value },
      recipient,
    })
  }

  function edit() {
    reset()
    setStep({ name: 'form' })
  }

  function again() {
    reset()
    setRawAmount('')
    setRecipientId(null)
    setStep({ name: 'form' })
  }

  if (step.name === 'review' && state.status === 'success') {
    return (
      <section className="screen money-form">
        <h1>โอนเงิน</h1>
        <ResultSheet
          title="โอนเงินสำเร็จ"
          amount={step.command.amount}
          balance={state.result.balance}
          againLabel="โอนเงินอีกครั้ง"
          onAgain={again}
        />
      </section>
    )
  }

  if (step.name === 'review') {
    const confirm = () => void submit(step.command)
    return (
      <section className="screen money-form">
        <h1>โอนเงิน</h1>
        <div className="card mf-review">
          <dl className="mf-summary">
            <dt>โอนให้</dt>
            <dd>
              <span className="mf-picker-name">{step.recipient.name}</span>
              <span className="muted">{step.recipient.id}</span>
            </dd>
            <dt>จำนวนเงิน</dt>
            <dd className="mf-review-amount">{formatBaht(step.command.amount)}</dd>
          </dl>
        </div>
        <ErrorBanner error={state.status === 'error' ? state.error : null} onRetry={confirm} />
        <div className="mf-actions">
          <button type="button" className="mf-button-primary" disabled={inFlight} onClick={confirm}>
            ยืนยันโอนเงิน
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
      <h1>โอนเงิน</h1>
      <form
        className="mf-form"
        onSubmit={(e) => {
          e.preventDefault()
          review()
        }}
      >
        {outcome === null && <p className="muted">กำลังโหลดรายชื่อ…</p>}
        {outcome?.ok === false && (
          <ErrorBanner error={outcome.error} onRetry={() => setAttempt((n) => n + 1)} />
        )}
        {outcome?.ok && (
          <RecipientPicker
            accounts={outcome.accounts}
            currentUserId={userId}
            value={recipientId}
            onChange={setRecipientId}
          />
        )}
        <AmountInput label="จำนวนเงิน" value={rawAmount} onChange={(raw) => setRawAmount(raw)} />
        <button type="submit" className="mf-button-primary" disabled={!parsed.ok || recipient === undefined}>
          ถัดไป
        </button>
      </form>
    </section>
  )
}
