import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { SessionProvider } from '../lib/session'
import Home from './Home'

type Reply = { status: number; body: unknown }
type Handler = (path: string, userId: string | null) => Reply | Promise<Reply>

const ACCOUNTS = [
  { id: 'stu-001', kind: 'user', name: 'Demo Student A' },
  { id: 'stu-002', kind: 'user', name: 'Demo Student B' },
  { id: 'stu-003', kind: 'user', name: 'Demo Student C' },
  { id: 'mer-canteen', kind: 'merchant', name: 'โรงอาหารกลาง (demo)' },
  { id: 'mer-bookstore', kind: 'merchant', name: 'ร้านหนังสือ (demo)' },
  { id: 'bill-water', kind: 'biller', name: 'ค่าน้ำ (demo)' },
  { id: 'bill-electric', kind: 'biller', name: 'ค่าไฟ (demo)' },
]

const wallet = (userId: string, balance: number): Reply => {
  const account = ACCOUNTS.find((a) => a.id === userId)!
  return {
    status: 200,
    body: { user_id: userId, balance, currency: 'THB', name: account.name, kind: account.kind },
  }
}

const tx = (id: string, type: string, amount: number, counterparty: (typeof ACCOUNTS)[number] | null) => ({
  id,
  type,
  amount,
  counterparty,
  created_at: '2026-11-27T10:24:00Z',
})

let handler: Handler
let sent: Array<{ path: string; userId: string | null }>

beforeEach(() => {
  localStorage.clear()
  sent = []
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const path = String(input)
      const userId = new Headers(init?.headers).get('X-User-ID')
      sent.push({ path, userId })
      const { status, body } = await handler(path, userId)
      return new Response(JSON.stringify(body), { status })
    }),
  )
})

afterEach(() => {
  vi.unstubAllGlobals()
})

/** A server where every wallet is empty unless `balances` or `history` say otherwise. */
function serve(balances: Record<string, number> = {}, history: Record<string, unknown[]> = {}): Handler {
  return (path, userId) => {
    if (path === '/api/accounts') return { status: 200, body: { items: ACCOUNTS } }
    if (path === '/api/wallets/me') return wallet(userId!, balances[userId!] ?? 0)
    if (path.startsWith('/api/transactions')) return { status: 200, body: { items: history[userId!] ?? [] } }
    return { status: 404, body: { error: 'not_found' } }
  }
}

function renderHome() {
  return render(
    <SessionProvider>
      <MemoryRouter>
        <Home />
      </MemoryRouter>
    </SessionProvider>,
  )
}

const balanceCard = () => screen.getByRole('region', { name: 'ยอดเงินคงเหลือ' })
const recent = () => screen.getByRole('region', { name: 'รายการล่าสุด' })

describe('Home', () => {
  it('shows ฿ 0.00 and an empty state for a fresh account', async () => {
    handler = serve()
    renderHome()

    expect(screen.getByRole('heading', { level: 1 }).textContent).toBe('หน้าหลัก')
    await waitFor(() => expect(within(balanceCard()).getByText('฿ 0.00')).toBeTruthy())
    expect(within(recent()).getByText('ยังไม่มีรายการ')).toBeTruthy()
    expect(within(recent()).queryByRole('listitem')).toBeNull()
    expect(sent).toContainEqual({ path: '/api/wallets/me', userId: 'stu-001' })
    expect(sent).toContainEqual({ path: '/api/transactions?limit=5', userId: 'stu-001' })
  })

  it('shows the balance and the latest rows newest first', async () => {
    handler = serve(
      { 'stu-001': 30500 },
      {
        'stu-001': [
          tx('t3', 'payment', -4500, ACCOUNTS[5]),
          tx('t2', 'transfer_out', -15000, ACCOUNTS[1]),
          tx('t1', 'topup', 50000, null),
        ],
      },
    )
    renderHome()

    await waitFor(() => expect(within(balanceCard()).getByText('฿ 305.00')).toBeTruthy())
    const rows = within(recent()).getAllByRole('listitem')
    expect(rows.map((r) => r.querySelector('.money-in, .money-out')?.textContent)).toEqual([
      '−฿ 45.00',
      '−฿ 150.00',
      '+฿ 500.00',
    ])
    expect(within(rows[0]).getByText('จ่ายบิล')).toBeTruthy()
    expect(within(rows[1]).getByText('โอนเงิน')).toBeTruthy()
    expect(within(rows[2]).getByText('เติมเงิน')).toBeTruthy()
  })

  it('offers exactly four quick actions and a จ่ายบิล card', async () => {
    handler = serve()
    renderHome()
    await waitFor(() => expect(within(balanceCard()).getByText('฿ 0.00')).toBeTruthy())

    const actions = screen.getByRole('navigation', { name: 'เมนูลัด' })
    expect(within(actions).getAllByRole('link').map((a) => [a.textContent, a.getAttribute('href')])).toEqual([
      ['เติมเงิน', '/topup'],
      ['โอนเงิน', '/transfer'],
      ['สแกนจ่าย', '/scan'],
      ['รายการ', '/history'],
    ])
    expect(screen.getByRole('link', { name: /จ่ายบิล/ }).getAttribute('href')).toBe('/bills')
  })

  it('lists all seven accounts in the switcher with the current one selected', async () => {
    handler = serve()
    renderHome()

    const switcher = screen.getByRole('combobox', { name: 'บัญชีที่ใช้งาน' }) as HTMLSelectElement
    await waitFor(() => expect(within(switcher).getAllByRole('option')).toHaveLength(7))
    expect(within(switcher).getAllByRole('option').map((o) => (o as HTMLOptionElement).value)).toEqual(
      ACCOUNTS.map((a) => a.id),
    )
    expect(switcher.value).toBe('stu-001')
  })

  it('refetches the balance and rows when the account changes', async () => {
    handler = serve(
      { 'stu-001': 30500, 'stu-002': 15000 },
      { 'stu-002': [tx('t9', 'transfer_in', 15000, ACCOUNTS[0])] },
    )
    renderHome()
    const switcher = screen.getByRole('combobox', { name: 'บัญชีที่ใช้งาน' })
    await waitFor(() => expect(within(switcher).getAllByRole('option')).toHaveLength(7))
    await waitFor(() => expect(within(balanceCard()).getByText('฿ 305.00')).toBeTruthy())

    fireEvent.change(switcher, { target: { value: 'stu-002' } })

    await waitFor(() => expect(within(balanceCard()).getByText('฿ 150.00')).toBeTruthy())
    const rows = within(recent()).getAllByRole('listitem')
    expect(rows).toHaveLength(1)
    expect(within(rows[0]).getByText('รับเงิน')).toBeTruthy()
    expect(within(rows[0]).getByText('+฿ 150.00')).toBeTruthy()
    expect(sent).toContainEqual({ path: '/api/wallets/me', userId: 'stu-002' })
    expect(sent).toContainEqual({ path: '/api/transactions?limit=5', userId: 'stu-002' })
    expect(localStorage.getItem('campus-wallet.user-id')).toBe('stu-002')
  })

  it('never shows a late reply for the previous account', async () => {
    let releaseOld!: () => void
    const oldReply = new Promise<void>((resolve) => (releaseOld = resolve))
    const fast = serve({ 'stu-001': 99900, 'stu-002': 15000 })
    handler = async (path, userId) => {
      if (userId === 'stu-001' && path !== '/api/accounts') await oldReply
      return fast(path, userId)
    }
    renderHome()
    const switcher = screen.getByRole('combobox', { name: 'บัญชีที่ใช้งาน' })
    await waitFor(() => expect(within(switcher).getAllByRole('option')).toHaveLength(7))

    fireEvent.change(switcher, { target: { value: 'stu-002' } })
    await waitFor(() => expect(within(balanceCard()).getByText('฿ 150.00')).toBeTruthy())
    await act(async () => releaseOld())

    expect(within(balanceCard()).getByText('฿ 150.00')).toBeTruthy()
    expect(within(balanceCard()).queryByText('฿ 999.00')).toBeNull()
  })

  it('shows a loading state until the wallet arrives', async () => {
    let release!: () => void
    const gate = new Promise<void>((resolve) => (release = resolve))
    const fast = serve({ 'stu-001': 1200 })
    handler = async (path, userId) => {
      await gate
      return fast(path, userId)
    }
    renderHome()

    expect(within(balanceCard()).getByText('กำลังโหลด…')).toBeTruthy()
    expect(within(balanceCard()).queryByText(/฿/)).toBeNull()
    await act(async () => release())
    await waitFor(() => expect(within(balanceCard()).getByText('฿ 12.00')).toBeTruthy())
  })

  it('shows the Thai error and recovers on retry', async () => {
    let failing = true
    const healthy = serve({ 'stu-001': 30500 })
    handler = (path, userId) =>
      failing && path === '/api/wallets/me' ? { status: 500, body: { error: 'internal' } } : healthy(path, userId)
    renderHome()

    const alert = await screen.findByRole('alert')
    expect(alert.textContent).toContain('ระบบขัดข้อง กรุณาลองใหม่อีกครั้ง')
    expect(within(balanceCard()).queryByText(/฿/)).toBeNull()

    failing = false
    fireEvent.click(within(alert).getByRole('button', { name: 'ลองอีกครั้ง' }))

    await waitFor(() => expect(within(balanceCard()).getByText('฿ 305.00')).toBeTruthy())
    expect(screen.queryByRole('alert')).toBeNull()
  })
})
