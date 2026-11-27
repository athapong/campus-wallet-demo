import { useEffect, useState } from 'react'
import { BillerList } from '../components/BillerList'
import { ErrorBanner } from '../components/ErrorBanner'
import { PayConfirm } from '../components/PayConfirm'
import { ApiError, type Account } from '../lib/api'
import { useApi } from '../lib/session'
import '../styles/pay.css'

type Directory = { status: 'loading' } | { status: 'ready'; accounts: Account[] } | { status: 'error'; error: ApiError }

export default function Bills() {
  const api = useApi()
  const [attempt, setAttempt] = useState(0)
  const [directory, setDirectory] = useState<Directory>({ status: 'loading' })
  const [selected, setSelected] = useState<Account | null>(null)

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

  function retry() {
    setDirectory({ status: 'loading' })
    setAttempt((n) => n + 1)
  }

  return (
    <section className="screen pay-screen">
      <h1>จ่ายบิล</h1>

      {selected !== null ? (
        <PayConfirm
          key={selected.id}
          payee={selected}
          onCancel={() => setSelected(null)}
          onDone={() => setSelected(null)}
        />
      ) : directory.status === 'error' ? (
        <ErrorBanner error={directory.error} onRetry={retry} />
      ) : directory.status === 'loading' ? (
        <p className="muted">กำลังโหลด…</p>
      ) : (
        <>
          <p className="muted">เลือกผู้ให้บริการที่ต้องการจ่าย</p>
          <BillerList billers={directory.accounts.filter((a) => a.kind === 'biller')} onSelect={setSelected} />
        </>
      )}
    </section>
  )
}
