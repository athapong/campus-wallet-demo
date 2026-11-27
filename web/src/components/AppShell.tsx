import { Outlet } from 'react-router'
import { BottomNav } from './BottomNav'

export function AppShell() {
  return (
    <div className="app-shell">
      <p className="sandbox-notice">เงินจำลองเท่านั้น</p>
      <main className="app-main">
        <Outlet />
      </main>
      <BottomNav />
    </div>
  )
}
