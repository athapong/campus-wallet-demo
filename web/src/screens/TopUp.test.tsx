import { fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { SessionProvider } from '../lib/session'
import TopUp from './TopUp'

type Reply = { status: number; body: unknown }
type Sent = { method: string; url: string; key: string | null; body: unknown }

let replies: Array<Reply | Promise<Reply>>
let sent: Sent[]

beforeEach(() => {
  localStorage.clear()
  replies = []
  sent = []
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const headers = new Headers(init?.headers)
      sent.push({
        method: init?.method ?? 'GET',
        url: String(input),
        key: headers.get('Idempotency-Key'),
        body: typeof init?.body === 'string' ? JSON.parse(init.body) : undefined,
      })
      const next = replies.shift()
      if (next === undefined) throw new Error('no reply queued')
      const { status, body } = await next
      return new Response(JSON.stringify(body), { status })
    }),
  )
})

afterEach(() => {
  vi.unstubAllGlobals()
})

function renderTopUp() {
  return render(
    <SessionProvider>
      <MemoryRouter initialEntries={['/topup']}>
        <TopUp />
      </MemoryRouter>
    </SessionProvider>,
  )
}

const posts = () => sent.filter((s) => s.method === 'POST')

function chooseAndConfirmStep(chip: string) {
  fireEvent.click(screen.getByRole('button', { name: chip }))
  fireEvent.click(screen.getByRole('button', { name: 'ถัดไป' }))
}

describe('TopUp', () => {
  it('offers ฿100, ฿500 and ฿1,000 presets that fill the amount', () => {
    renderTopUp()

    expect(screen.getByRole('heading', { name: 'เติมเงิน' })).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: '฿500' }))

    expect((screen.getByLabelText('จำนวนเงิน') as HTMLInputElement).value).toBe('500')
    expect(screen.getByRole('button', { name: '฿500' }).getAttribute('aria-pressed')).toBe('true')
    expect(screen.getByRole('button', { name: '฿100' }).getAttribute('aria-pressed')).toBe('false')
    expect(screen.getByRole('button', { name: '฿1,000' }).getAttribute('aria-pressed')).toBe('false')
  })

  it('keeps the next button disabled until the amount is valid', () => {
    renderTopUp()
    const next = screen.getByRole('button', { name: 'ถัดไป' }) as HTMLButtonElement
    expect(next.disabled).toBe(true)

    fireEvent.change(screen.getByLabelText('จำนวนเงิน'), { target: { value: '12.345' } })
    expect(next.disabled).toBe(true)

    fireEvent.change(screen.getByLabelText('จำนวนเงิน'), { target: { value: '12.5' } })
    expect(next.disabled).toBe(false)
  })

  it('tops up a custom amount in satang after confirmation and shows the new balance', async () => {
    replies.push({ status: 201, body: { transaction_id: 'tx-1', balance: 126250 } })
    renderTopUp()

    fireEvent.change(screen.getByLabelText('จำนวนเงิน'), { target: { value: '12.5' } })
    fireEvent.click(screen.getByRole('button', { name: 'ถัดไป' }))
    expect(screen.getByText('฿ 12.50')).toBeTruthy()
    expect(posts()).toHaveLength(0)

    fireEvent.click(screen.getByRole('button', { name: 'ยืนยันเติมเงิน' }))

    expect(await screen.findByRole('heading', { name: 'เติมเงินสำเร็จ' })).toBeTruthy()
    expect(screen.getByText('฿ 1,262.50')).toBeTruthy()
    expect(screen.getByRole('link', { name: 'กลับหน้าหลัก' }).getAttribute('href')).toBe('/')
    expect(posts()).toEqual([
      { method: 'POST', url: '/api/topups', key: expect.stringMatching(/^[0-9a-f-]{36}$/), body: { amount: 1250 } },
    ])
  })

  it('sends one request when confirm is tapped twice while in flight', async () => {
    let release: (reply: Reply) => void = () => {}
    replies.push(new Promise<Reply>((resolve) => (release = resolve)))
    renderTopUp()

    chooseAndConfirmStep('฿1,000')
    const confirm = screen.getByRole('button', { name: 'ยืนยันเติมเงิน' }) as HTMLButtonElement
    fireEvent.click(confirm)
    fireEvent.click(confirm)
    expect(confirm.disabled).toBe(true)

    release({ status: 201, body: { transaction_id: 'tx-1', balance: 100000 } })
    expect(await screen.findByRole('heading', { name: 'เติมเงินสำเร็จ' })).toBeTruthy()
    expect(posts()).toHaveLength(1)
    expect(posts()[0].body).toEqual({ amount: 100000 })
  })

  it('keeps the confirmation on failure and retries with the same key', async () => {
    replies.push(
      { status: 500, body: { error: 'internal' } },
      { status: 201, body: { transaction_id: 'tx-1', balance: 10000 } },
    )
    renderTopUp()

    chooseAndConfirmStep('฿100')
    fireEvent.click(screen.getByRole('button', { name: 'ยืนยันเติมเงิน' }))

    expect((await screen.findByRole('alert')).textContent).toContain('ระบบขัดข้อง กรุณาลองใหม่อีกครั้ง')
    expect(screen.getByText('฿ 100.00')).toBeTruthy()

    fireEvent.click(screen.getByRole('button', { name: 'ลองอีกครั้ง' }))
    expect(await screen.findByRole('heading', { name: 'เติมเงินสำเร็จ' })).toBeTruthy()

    expect(posts()).toHaveLength(2)
    expect(posts()[1].key).toBe(posts()[0].key)
  })

  it('returns to the form with the amount kept when the user edits', () => {
    renderTopUp()

    chooseAndConfirmStep('฿500')
    fireEvent.click(screen.getByRole('button', { name: 'แก้ไข' }))

    expect((screen.getByLabelText('จำนวนเงิน') as HTMLInputElement).value).toBe('500')
  })

  it('starts a fresh top-up from the result sheet', async () => {
    replies.push({ status: 201, body: { transaction_id: 'tx-1', balance: 10000 } })
    renderTopUp()

    chooseAndConfirmStep('฿100')
    fireEvent.click(screen.getByRole('button', { name: 'ยืนยันเติมเงิน' }))
    fireEvent.click(await screen.findByRole('button', { name: 'เติมเงินอีกครั้ง' }))

    expect((screen.getByLabelText('จำนวนเงิน') as HTMLInputElement).value).toBe('')
    expect(screen.queryByRole('heading', { name: 'เติมเงินสำเร็จ' })).toBeNull()
  })
})
