import { act, fireEvent, render, screen, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { SessionProvider } from '../lib/session'
import { paid, stubPayServer, type Reply } from './payTestServer'
import Scan from './Scan'

let server: ReturnType<typeof stubPayServer>

beforeEach(() => {
  localStorage.clear()
  server = stubPayServer()
})

afterEach(() => {
  vi.unstubAllGlobals()
})

async function renderScan() {
  render(
    <SessionProvider>
      <MemoryRouter initialEntries={['/scan']}>
        <Scan />
      </MemoryRouter>
    </SessionProvider>,
  )
  await screen.findByRole('button', { name: /โรงอาหารกลาง \(demo\)/ })
}

function paste(raw: string) {
  fireEvent.change(screen.getByLabelText('วางข้อความจาก QR'), { target: { value: raw } })
  fireEvent.click(screen.getByRole('button', { name: 'ดำเนินการต่อ' }))
}

const confirmSheet = () => screen.getByRole('region', { name: 'ยืนยันการจ่ายเงิน' })
const confirmButton = () => screen.getByRole('button', { name: 'ยืนยันจ่าย' }) as HTMLButtonElement

describe('Scan', () => {
  it('labels the demo QR chips with payee names from the directory', async () => {
    await renderScan()

    const chips = screen.getAllByRole('button', { name: /\(demo\)/ }).map((b) => b.textContent)
    expect(chips).toEqual([
      'โรงอาหารกลาง (demo)฿ 45.00',
      'ร้านหนังสือ (demo)',
      'ค่าน้ำ (demo)',
      'ค่าไฟ (demo)',
    ])
  })

  it('pays a pasted canteen QR with amount 4500 once and shows the new balance', async () => {
    server.payments.push(paid(45500))
    await renderScan()

    paste('wallet://pay?payee=mer-canteen&amount=4500')

    const sheet = confirmSheet()
    expect(within(sheet).getByText('โรงอาหารกลาง (demo)')).toBeTruthy()
    expect(within(sheet).getByText('฿ 45.00')).toBeTruthy()
    expect(within(sheet).queryByLabelText('จำนวนเงิน')).toBeNull()
    expect(server.sent).toHaveLength(0)

    await act(async () => {
      fireEvent.click(confirmButton())
    })

    expect(server.sent).toHaveLength(1)
    expect(server.sent[0].body).toEqual({ payee_id: 'mer-canteen', amount: 4500 })
    expect(server.sent[0].userId).toBe('stu-001')
    expect(server.sent[0].key).toMatch(/^[0-9a-f-]{36}$/)

    const result = screen.getByRole('status')
    expect(within(result).getByText('จ่ายเงินสำเร็จ')).toBeTruthy()
    expect(within(result).getByText('฿ 455.00')).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'ยืนยันจ่าย' })).toBeNull()

    fireEvent.click(screen.getByRole('button', { name: 'เสร็จสิ้น' }))
    expect(screen.queryByRole('status')).toBeNull()
    expect((screen.getByLabelText('วางข้อความจาก QR') as HTMLTextAreaElement).value).toBe('')
    expect(server.sent).toHaveLength(1)
  })

  it('sends one payment when confirm is pressed twice while the first is in flight', async () => {
    let release!: (reply: Reply) => void
    server.payments.push(new Promise<Reply>((resolve) => (release = resolve)))
    await renderScan()
    paste('wallet://pay?payee=mer-canteen&amount=4500')

    fireEvent.click(confirmButton())
    expect(confirmButton().disabled).toBe(true)
    fireEvent.click(confirmButton())

    await act(async () => release(paid(45500)))
    expect(server.sent).toHaveLength(1)
  })

  it('asks for an amount when the QR has none and pays what was entered', async () => {
    server.payments.push(paid(38000))
    await renderScan()

    fireEvent.click(screen.getByRole('button', { name: 'ค่าน้ำ (demo)' }))

    const sheet = confirmSheet()
    expect(within(sheet).getByText('ค่าน้ำ (demo)')).toBeTruthy()
    expect(confirmButton().disabled).toBe(true)

    fireEvent.change(within(sheet).getByLabelText('จำนวนเงิน'), { target: { value: '120' } })
    expect(confirmButton().disabled).toBe(false)
    await act(async () => {
      fireEvent.click(confirmButton())
    })

    expect(server.sent.map((s) => s.body)).toEqual([{ payee_id: 'bill-water', amount: 12000 }])
    expect(within(screen.getByRole('status')).getByText('฿ 380.00')).toBeTruthy()
  })

  it.each([
    ['http://pay?payee=mer-canteen&amount=4500', 'QR นี้ไม่ใช่ QR สำหรับจ่ายเงิน'],
    ['wallet://pay?payee=mer-canteen&amount=45.00', 'จำนวนเงินใน QR ไม่ถูกต้อง'],
    ['wallet://pay?amount=4500', 'QR นี้ไม่มีผู้รับเงิน'],
    ['not a qr', 'อ่าน QR ไม่ได้'],
  ])('rejects the malformed QR %j with a Thai error and sends nothing', async (raw, message) => {
    await renderScan()

    paste(raw)

    expect(screen.getByRole('alert').textContent).toBe(message)
    expect(screen.queryByRole('region', { name: 'ยืนยันการจ่ายเงิน' })).toBeNull()
    expect(server.sent).toHaveLength(0)
  })

  it('shows the Thai not-found message for a payee outside the directory and sends nothing', async () => {
    await renderScan()

    paste('wallet://pay?payee=mer-ghost&amount=100')

    expect(screen.getByRole('alert').textContent).toBe('ไม่พบผู้รับเงิน')
    expect(screen.queryByRole('region', { name: 'ยืนยันการจ่ายเงิน' })).toBeNull()
    expect(server.sent).toHaveLength(0)
  })

  it('shows the Thai not-found message when the API answers 404', async () => {
    server.payments.push({ status: 404, body: { error: 'not_found' } })
    await renderScan()
    paste('wallet://pay?payee=mer-canteen&amount=4500')

    await act(async () => {
      fireEvent.click(confirmButton())
    })

    expect(server.sent).toHaveLength(1)
    expect(within(confirmSheet()).getByRole('alert').textContent).toContain('ไม่พบผู้รับเงิน')
    expect(screen.queryByRole('status')).toBeNull()
  })

  it('shows the Thai insufficient-funds message and keeps the sheet open', async () => {
    server.payments.push({ status: 422, body: { error: 'insufficient_funds' } })
    await renderScan()
    paste('wallet://pay?payee=mer-canteen&amount=4500')

    await act(async () => {
      fireEvent.click(confirmButton())
    })

    expect(within(confirmSheet()).getByRole('alert').textContent).toContain('ยอดเงินไม่เพียงพอ')
    expect(confirmButton().disabled).toBe(false)
  })
})
