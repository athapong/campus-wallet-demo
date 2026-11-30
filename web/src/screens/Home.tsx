import { useCallback, useId } from 'react'
import { Link } from 'react-router'
import { BalanceCard } from '../components/BalanceCard'
import { BillsCard } from '../components/BillsCard'
import { ErrorBanner } from '../components/ErrorBanner'
import { QuickActions } from '../components/QuickActions'
import { TxList } from '../components/TxList'
import { useLoad } from '../components/useLoad'
import { UserSwitcher } from '../components/UserSwitcher'
import { useApi } from '../lib/session'
import '../styles/home.css'

export default function Home() {
  const api = useApi()
  const recentId = useId()
  const load = useCallback(() => Promise.all([api.wallet(), api.transactions(5)]), [api])
  const { state, retry } = useLoad(load)
  const ready = state.status === 'ready' ? state.data : null

  return (
    <section className="screen home">
      <header className="screen-header">
        <h1>หน้าหลัก</h1>
        <UserSwitcher />
      </header>
      {state.status === 'error' && <ErrorBanner error={state.error} onRetry={retry} />}
      <BalanceCard balance={ready ? ready[0].balance : null} loading={state.status === 'loading'} />
      <QuickActions />
      <BillsCard />
      <section className="recent" aria-labelledby={recentId}>
        <div className="section-head">
          <h2 id={recentId}>รายการล่าสุด</h2>
          <Link to="/history">ดูทั้งหมด</Link>
        </div>
        {state.status === 'loading' && <p className="muted">กำลังโหลด…</p>}
        {ready && <TxList items={ready[1]} />}
      </section>
    </section>
  )
}
