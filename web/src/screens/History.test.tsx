import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { SessionProvider, useSession } from '../lib/session'
import History from './History'

type Reply = { status: number; body: unknown }

const STUDENT_B = { id: 'stu-002', kind: 'user', name: 'Demo Student B' }
const WATER = { id: 'bill-water', kind: 'biller', name: 'ค่าน้ำ (demo)' }
const STUDENT_A = { id: 'stu-001', kind: 'user', name: 'Demo Student A' }

const tx = (id: string, type: string, amount: number, counterparty: object | null) => ({
  id,
  type,
  amount,
  counterparty,
  created_at: '2026-11-27T10:24:00Z',
})

let reply: (path: string, userId: string | null) => Reply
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
      const { status, body } = reply(path, userId)
      return new Response(JSON.stringify(body), { status })
    }),
  )
})

afterEach(() => {
  vi.unstubAllGlobals()
})

function SwitchTo({ id }: { id: string }) {
  const { setUserId } = useSession()
  return (
    <button type="button" onClick={() => setUserId(id)}>
      switch
    </button>
  )
}

function renderHistory() {
  return render(
    <SessionProvider>
      <MemoryRouter>
        <SwitchTo id="bill-water" />
        <History />
      </MemoryRouter>
    </SessionProvider>,
  )
}

describe('History', () => {
  it('asks for up to 100 rows and shows every one newest first', async () => {
    const items = Array.from({ length: 12 }, (_, i) => tx(`t${12 - i}`, 'transfer_out', -(12 - i) * 100, STUDENT_B))
    items.push(tx('t0', 'topup', 500000, null))
    reply = () => ({ status: 200, body: { items } })
    renderHistory()

    expect(screen.getByRole('heading', { level: 1 }).textContent).toBe('รายการ')
    await waitFor(() => expect(screen.getAllByRole('listitem')).toHaveLength(13))
    const amounts = screen.getAllByRole('listitem').map((li) => li.querySelector('.money-in, .money-out')?.textContent)
    expect(amounts[0]).toBe('−฿ 12.00')
    expect(amounts[11]).toBe('−฿ 1.00')
    expect(amounts[12]).toBe('+฿ 5,000.00')
    expect(sent).toEqual([{ path: '/api/transactions?limit=100', userId: 'stu-001' }])
  })

  it('shows an empty state for an account with no history', async () => {
    reply = () => ({ status: 200, body: { items: [] } })
    renderHistory()
    expect(await screen.findByText('ยังไม่มีรายการ')).toBeTruthy()
    expect(screen.queryByRole('listitem')).toBeNull()
  })

  it('shows a loading state before the reply', () => {
    reply = () => ({ status: 200, body: { items: [] } })
    renderHistory()
    expect(screen.getByText('กำลังโหลด…')).toBeTruthy()
  })

  it('refetches for the new account after a switch', async () => {
    reply = (_, userId) => ({
      status: 200,
      body: {
        items:
          userId === 'bill-water'
            ? [tx('p1', 'payment', 4500, STUDENT_A)]
            : [tx('p0', 'payment', -4500, WATER)],
      },
    })
    renderHistory()
    await waitFor(() => expect(screen.getByText('จ่ายบิล')).toBeTruthy())

    fireEvent.click(screen.getByRole('button', { name: 'switch' }))

    await waitFor(() => expect(screen.getByText('รับชำระ')).toBeTruthy())
    const row = screen.getByRole('listitem')
    expect(within(row).getByText('+฿ 45.00').classList.contains('money-in')).toBe(true)
    expect(within(row).getByText('Demo Student A')).toBeTruthy()
    expect(screen.queryByText('จ่ายบิล')).toBeNull()
    expect(sent.at(-1)).toEqual({ path: '/api/transactions?limit=100', userId: 'bill-water' })
  })

  it('shows the Thai error and recovers on retry', async () => {
    let failing = true
    reply = () =>
      failing
        ? { status: 401, body: { error: 'unauthenticated' } }
        : { status: 200, body: { items: [tx('t1', 'topup', 50000, null)] } }
    renderHistory()

    const alert = await screen.findByRole('alert')
    expect(alert.textContent).toContain('ไม่พบบัญชีนี้ กรุณาเลือกบัญชีใหม่')

    failing = false
    fireEvent.click(within(alert).getByRole('button', { name: 'ลองอีกครั้ง' }))

    await waitFor(() => expect(screen.getByText('+฿ 500.00')).toBeTruthy())
    expect(screen.queryByRole('alert')).toBeNull()
  })
})
