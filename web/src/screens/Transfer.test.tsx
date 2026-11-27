import { fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { SESSION_STORAGE_KEY, SessionProvider } from '../lib/session'
import Transfer from './Transfer'

type Reply = { status: number; body: unknown }
type Sent = { method: string; url: string; key: string | null; userId: string | null; body: unknown }

const ACCOUNTS = {
  items: [
    { id: 'stu-001', kind: 'user', name: 'Demo Student A' },
    { id: 'stu-002', kind: 'user', name: 'Demo Student B' },
    { id: 'stu-003', kind: 'user', name: 'Demo Student C' },
    { id: 'mer-canteen', kind: 'merchant', name: 'โรงอาหารกลาง (demo)' },
    { id: 'mer-bookstore', kind: 'merchant', name: 'ร้านหนังสือ (demo)' },
    { id: 'bill-water', kind: 'biller', name: 'ค่าน้ำ (demo)' },
    { id: 'bill-electric', kind: 'biller', name: 'ค่าไฟ (demo)' },
  ],
}

let postReplies: Array<Reply | Promise<Reply>>
let accountsReply: Reply
let sent: Sent[]

beforeEach(() => {
  localStorage.clear()
  postReplies = []
  accountsReply = { status: 200, body: ACCOUNTS }
  sent = []
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const headers = new Headers(init?.headers)
      const method = init?.method ?? 'GET'
      sent.push({
        method,
        url: String(input),
        key: headers.get('Idempotency-Key'),
        userId: headers.get('X-User-ID'),
        body: typeof init?.body === 'string' ? JSON.parse(init.body) : undefined,
      })
      let reply: Reply | Promise<Reply> | undefined
      if (method === 'GET' && String(input) === '/api/accounts') reply = accountsReply
      if (method === 'POST') reply = postReplies.shift()
      if (reply === undefined) throw new Error(`no reply queued for ${method} ${String(input)}`)
      const { status, body } = await reply
      return new Response(JSON.stringify(body), { status })
    }),
  )
})

afterEach(() => {
  vi.unstubAllGlobals()
})

function renderTransfer() {
  return render(
    <SessionProvider>
      <MemoryRouter initialEntries={['/transfer']}>
        <Transfer />
      </MemoryRouter>
    </SessionProvider>,
  )
}

const posts = () => sent.filter((s) => s.method === 'POST')

async function fillAndReview(recipient: string, amount: string) {
  fireEvent.click(await screen.findByRole('radio', { name: new RegExp(recipient) }))
  fireEvent.change(screen.getByLabelText('จำนวนเงิน'), { target: { value: amount } })
  fireEvent.click(screen.getByRole('button', { name: 'ถัดไป' }))
}

describe('Transfer', () => {
  it('lists only the other user accounts as recipients', async () => {
    renderTransfer()

    expect(screen.getByRole('heading', { name: 'โอนเงิน' })).toBeTruthy()
    await screen.findByRole('radio', { name: /Demo Student B/ })
    const names = screen.getAllByRole('radio').map((r) => r.closest('label')?.textContent ?? '')

    expect(names).toHaveLength(2)
    expect(names[0]).toContain('Demo Student B')
    expect(names[1]).toContain('Demo Student C')
    expect(screen.queryByText(/Demo Student A/)).toBeNull()
    expect(screen.queryByText(/โรงอาหารกลาง/)).toBeNull()
    expect(screen.queryByText(/ค่าน้ำ/)).toBeNull()
  })

  it('hides whichever account is current', async () => {
    localStorage.setItem(SESSION_STORAGE_KEY, 'stu-002')
    renderTransfer()

    await screen.findByRole('radio', { name: /Demo Student A/ })
    expect(screen.getAllByRole('radio')).toHaveLength(2)
    expect(screen.queryByRole('radio', { name: /Demo Student B/ })).toBeNull()
    expect(screen.getByRole('radio', { name: /Demo Student C/ })).toBeTruthy()
  })

  it('needs a recipient and a valid amount before review', async () => {
    renderTransfer()
    const next = screen.getByRole('button', { name: 'ถัดไป' }) as HTMLButtonElement

    fireEvent.change(screen.getByLabelText('จำนวนเงิน'), { target: { value: '250' } })
    expect(next.disabled).toBe(true)

    fireEvent.click(await screen.findByRole('radio', { name: /Demo Student B/ }))
    expect(next.disabled).toBe(false)
  })

  it('transfers after confirmation and shows the new balance', async () => {
    postReplies.push({ status: 201, body: { transaction_id: 'tx-1', balance: 75000 } })
    renderTransfer()

    await fillAndReview('Demo Student B', '250')
    expect(screen.getByText('฿ 250.00')).toBeTruthy()
    expect(screen.getByText(/Demo Student B/)).toBeTruthy()
    expect(posts()).toHaveLength(0)

    fireEvent.click(screen.getByRole('button', { name: 'ยืนยันโอนเงิน' }))

    expect(await screen.findByRole('heading', { name: 'โอนเงินสำเร็จ' })).toBeTruthy()
    expect(screen.getByText('฿ 750.00')).toBeTruthy()
    expect(screen.getByRole('link', { name: 'กลับหน้าหลัก' }).getAttribute('href')).toBe('/')
    expect(posts()).toEqual([
      {
        method: 'POST',
        url: '/api/transfers',
        key: expect.stringMatching(/^[0-9a-f-]{36}$/),
        userId: 'stu-001',
        body: { to_user_id: 'stu-002', amount: 25000 },
      },
    ])
  })

  it('sends one request when confirm is tapped twice while in flight', async () => {
    let release: (reply: Reply) => void = () => {}
    postReplies.push(new Promise<Reply>((resolve) => (release = resolve)))
    renderTransfer()

    await fillAndReview('Demo Student C', '1')
    const confirm = screen.getByRole('button', { name: 'ยืนยันโอนเงิน' }) as HTMLButtonElement
    fireEvent.click(confirm)
    fireEvent.click(confirm)
    expect(confirm.disabled).toBe(true)

    release({ status: 201, body: { transaction_id: 'tx-1', balance: 0 } })
    expect(await screen.findByRole('heading', { name: 'โอนเงินสำเร็จ' })).toBeTruthy()
    expect(posts()).toHaveLength(1)
  })

  it('shows ยอดเงินไม่เพียงพอ on insufficient funds and keeps the form', async () => {
    postReplies.push({ status: 422, body: { error: 'insufficient_funds' } })
    renderTransfer()

    await fillAndReview('Demo Student B', '5000')
    fireEvent.click(screen.getByRole('button', { name: 'ยืนยันโอนเงิน' }))

    expect((await screen.findByRole('alert')).textContent).toContain('ยอดเงินไม่เพียงพอ')
    expect(screen.queryByRole('heading', { name: 'โอนเงินสำเร็จ' })).toBeNull()

    fireEvent.click(screen.getByRole('button', { name: 'แก้ไข' }))
    expect((screen.getByLabelText('จำนวนเงิน') as HTMLInputElement).value).toBe('5000')
    expect((screen.getByRole('radio', { name: /Demo Student B/ }) as HTMLInputElement).checked).toBe(true)
  })

  it('reuses the key when the same transfer is retried after a failure', async () => {
    postReplies.push(
      { status: 422, body: { error: 'insufficient_funds' } },
      { status: 201, body: { transaction_id: 'tx-1', balance: 0 } },
    )
    renderTransfer()

    await fillAndReview('Demo Student B', '5000')
    fireEvent.click(screen.getByRole('button', { name: 'ยืนยันโอนเงิน' }))
    await screen.findByRole('alert')
    fireEvent.click(screen.getByRole('button', { name: 'ลองอีกครั้ง' }))
    await screen.findByRole('heading', { name: 'โอนเงินสำเร็จ' })

    expect(posts()).toHaveLength(2)
    expect(posts()[1].key).toBe(posts()[0].key)
  })

  it.each([
    [400, 'invalid_request', 'คำขอไม่ถูกต้อง'],
    [400, 'invalid_amount', 'จำนวนเงินไม่ถูกต้อง'],
    [400, 'missing_idempotency_key', 'คำขอไม่สมบูรณ์ กรุณาลองใหม่'],
    [401, 'unauthenticated', 'ไม่พบบัญชีนี้ กรุณาเลือกบัญชีใหม่'],
    [404, 'not_found', 'ไม่พบผู้รับเงิน'],
    [409, 'idempotency_conflict', 'รายการนี้ถูกส่งไปแล้วด้วยข้อมูลอื่น กรุณาเริ่มใหม่'],
    [422, 'insufficient_funds', 'ยอดเงินไม่เพียงพอ'],
    [422, 'self_transfer', 'โอนเงินให้ตัวเองไม่ได้'],
    [500, 'internal', 'ระบบขัดข้อง กรุณาลองใหม่อีกครั้ง'],
  ])('shows the Thai message for %i %s', async (status, error, message) => {
    postReplies.push({ status, body: { error } })
    renderTransfer()

    await fillAndReview('Demo Student B', '1')
    fireEvent.click(screen.getByRole('button', { name: 'ยืนยันโอนเงิน' }))

    expect((await screen.findByRole('alert')).textContent).toContain(message)
  })

  it('shows an error with a retry when the recipient list fails to load', async () => {
    accountsReply = { status: 500, body: { error: 'internal' } }
    renderTransfer()

    expect((await screen.findByRole('alert')).textContent).toContain('ระบบขัดข้อง กรุณาลองใหม่อีกครั้ง')

    accountsReply = { status: 200, body: ACCOUNTS }
    fireEvent.click(screen.getByRole('button', { name: 'ลองอีกครั้ง' }))
    expect(await screen.findByRole('radio', { name: /Demo Student B/ })).toBeTruthy()
  })
})
