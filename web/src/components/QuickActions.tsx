import { Link } from 'react-router'

const ACTIONS = [
  { to: '/topup', label: 'เติมเงิน', icon: 'M12 8v8M8 12h8M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18z' },
  { to: '/transfer', label: 'โอนเงิน', icon: 'M4 8h14l-4-4M20 16H6l4 4' },
  {
    to: '/scan',
    label: 'สแกนจ่าย',
    icon: 'M4 8V5a1 1 0 0 1 1-1h3M16 4h3a1 1 0 0 1 1 1v3M20 16v3a1 1 0 0 1-1 1h-3M8 20H5a1 1 0 0 1-1-1v-3M7 12h10',
  },
  { to: '/history', label: 'รายการ', icon: 'M8 6h12M8 12h12M8 18h12M4 6h.01M4 12h.01M4 18h.01' },
] as const

export function QuickActions() {
  return (
    <nav className="quick-actions" aria-label="เมนูลัด">
      {ACTIONS.map((action) => (
        <Link key={action.to} to={action.to}>
          <span className="quick-action-icon">
            <svg viewBox="0 0 24 24" aria-hidden="true" focusable="false">
              <path d={action.icon} />
            </svg>
          </span>
          <span>{action.label}</span>
        </Link>
      ))}
    </nav>
  )
}
