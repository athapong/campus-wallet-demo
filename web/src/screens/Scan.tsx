import { useEffect, useId, useMemo, useState, type FormEvent } from 'react'
import { PayConfirm } from '../components/PayConfirm'
import { QrChips } from '../components/QrChips'
import { ErrorBanner } from '../components/ErrorBanner'
import { ApiError, errorMessage, type Account } from '../lib/api'
import type { Satang } from '../lib/money'
import { parseQr, qrErrorMessages } from '../lib/qr'
import { useApi } from '../lib/session'
import '../styles/pay.css'

type Directory = { status: 'loading' } | { status: 'ready'; accounts: Account[] } | { status: 'error'; error: ApiError }
type Stage = { step: 'entry' } | { step: 'confirm'; payee: Account; amount?: Satang }

const isPayee = (account: Account) => account.kind === 'merchant' || account.kind === 'biller'

export default function Scan() {
  const api = useApi()
  const textareaId = useId()
  const [attempt, setAttempt] = useState(0)
  const [directory, setDirectory] = useState<Directory>({ status: 'loading' })
  const [stage, setStage] = useState<Stage>({ step: 'entry' })
  const [raw, setRaw] = useState('')
  const [entryError, setEntryError] = useState<string | null>(null)

  useEffect(() => {
    let live = true
    api.accounts().then(
      (accounts) => {
        if (live) setDirectory({ status: 'ready', accounts })
      },
      (err: unknown) => {
        if (live) setDirectory({ status: 'error', error: err instanceof ApiError ? err : new ApiError('internal', 0) })
      },
    )
    return () => {
      live = false
    }
  }, [api, attempt])

  const names = useMemo(
    () => new Map(directory.status === 'ready' ? directory.accounts.filter(isPayee).map((a) => [a.id, a.name]) : []),
    [directory],
  )

  function retry() {
    setDirectory({ status: 'loading' })
    setAttempt((n) => n + 1)
  }

  function proceed(text: string) {
    const parsed = parseQr(text)
    if (!parsed.ok) {
      setEntryError(qrErrorMessages[parsed.error])
      return
    }
    const { payeeId, amount } = parsed.value
    let payee: Account
    if (directory.status === 'ready') {
      const found = directory.accounts.find((a) => a.id === payeeId && isPayee(a))
      if (found === undefined) {
        setEntryError(errorMessage('not_found'))
        return
      }
      payee = found
    } else {
      // Without a directory the server is the judge of the payee; its 404 shows in the sheet.
      payee = { id: payeeId, kind: 'merchant', name: payeeId }
    }
    setEntryError(null)
    setStage({ step: 'confirm', payee, amount })
  }

  function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    proceed(raw)
  }

  function pick(qr: string) {
    setRaw(qr)
    proceed(qr)
  }

  return (
    <section className="screen pay-screen">
      <h1>สแกนจ่าย</h1>

      {stage.step === 'confirm' ? (
        <PayConfirm
          key={stage.payee.id + ':' + (stage.amount ?? '')}
          payee={stage.payee}
          amount={stage.amount}
          onCancel={() => setStage({ step: 'entry' })}
          onDone={() => {
            setStage({ step: 'entry' })
            setRaw('')
            setEntryError(null)
          }}
        />
      ) : (
        <>
          <p className="muted">วางข้อความจาก QR หรือเลือก QR ตัวอย่าง (จำลองการสแกน)</p>
          {directory.status === 'error' && <ErrorBanner error={directory.error} onRetry={retry} />}
          <form className="card pay-form" onSubmit={onSubmit}>
            <label htmlFor={textareaId} className="pay-label">
              วางข้อความจาก QR
            </label>
            <textarea
              id={textareaId}
              className="pay-textarea"
              rows={3}
              autoComplete="off"
              spellCheck={false}
              placeholder="wallet://pay?payee=..."
              value={raw}
              onChange={(e) => setRaw(e.target.value)}
            />
            <ErrorBanner error={entryError} />
            <button type="submit" className="pay-button pay-button-primary">
              ดำเนินการต่อ
            </button>
          </form>
          <QrChips names={names} onPick={pick} />
        </>
      )}
    </section>
  )
}
