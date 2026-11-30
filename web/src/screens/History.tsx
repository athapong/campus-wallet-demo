import { useCallback } from 'react'
import { ErrorBanner } from '../components/ErrorBanner'
import { TxList } from '../components/TxList'
import { useLoad } from '../components/useLoad'
import { useApi } from '../lib/session'
import '../styles/home.css'

export default function History() {
  const api = useApi()
  const load = useCallback(() => api.transactions(100), [api])
  const { state, retry } = useLoad(load)

  return (
    <section className="screen">
      <h1>รายการ</h1>
      {state.status === 'loading' && <p className="muted">กำลังโหลด…</p>}
      {state.status === 'error' && <ErrorBanner error={state.error} onRetry={retry} />}
      {state.status === 'ready' && <TxList items={state.data} />}
    </section>
  )
}
