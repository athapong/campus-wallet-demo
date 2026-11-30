import { Link } from 'react-router'

export function BillsCard() {
  return (
    <Link to="/bills" className="card bills-card">
      <span className="quick-action-icon">
        <svg viewBox="0 0 24 24" aria-hidden="true" focusable="false">
          <path d="M6 3h12v18l-3-2-3 2-3-2-3 2zM9 8h6M9 12h6" />
        </svg>
      </span>
      <span className="bills-card-text">
        <span className="bills-card-title">จ่ายบิล</span>
        <span className="muted">ค่าน้ำ ค่าไฟ</span>
      </span>
    </Link>
  )
}
