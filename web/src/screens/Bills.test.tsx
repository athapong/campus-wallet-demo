import { act, fireEvent, render, screen, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { SessionProvider } from '../lib/session'
import Bills from './Bills'
import { paid, stubPayServer } from './payTestServer'

let server: ReturnType<typeof stubPayServer>

beforeEach(() => {
  localStorage.clear()
  server = stubPayServer()
})

afterEach(() => {
  vi.unstubAllGlobals()
})

function renderBills() {
  render(
    <SessionProvider>
      <MemoryRouter initialEntries={['/bills']}>
        <Bills />
      </MemoryRouter>
    </SessionProvider>,
  )
}

describe('Bills', () => {
  it('lists only the billers', async () => {
    renderBills()

    const list = await screen.findByRole('list', { name: 'ผู้ให้บริการ' })
    expect(within(list).getAllByRole('button').map((b) => b.textContent)).toEqual(['ค่าน้ำ (demo)', 'ค่าไฟ (demo)'])
  })

  it('pays the picked biller the entered amount once and shows the new balance', async () => {
    server.payments.push(paid(25500))
    renderBills()

    fireEvent.click(await screen.findByRole('button', { name: 'ค่าไฟ (demo)' }))

    const sheet = screen.getByRole('region', { name: 'ยืนยันการจ่ายเงิน' })
    expect(within(sheet).getByText('ค่าไฟ (demo)')).toBeTruthy()
    fireEvent.change(within(sheet).getByLabelText('จำนวนเงิน'), { target: { value: '80' } })
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'ยืนยันจ่าย' }))
    })

    expect(server.sent.map((s) => s.body)).toEqual([{ payee_id: 'bill-electric', amount: 8000 }])
    expect(within(screen.getByRole('status')).getByText('฿ 255.00')).toBeTruthy()
  })

  it('goes back to the list on cancel without paying', async () => {
    renderBills()

    fireEvent.click(await screen.findByRole('button', { name: 'ค่าน้ำ (demo)' }))
    fireEvent.click(screen.getByRole('button', { name: 'ยกเลิก' }))

    expect(screen.queryByRole('region', { name: 'ยืนยันการจ่ายเงิน' })).toBeNull()
    expect(screen.getByRole('list', { name: 'ผู้ให้บริการ' })).toBeTruthy()
    expect(server.sent).toHaveLength(0)
  })

  it('shows a retryable Thai error when the directory fails to load', async () => {
    server.accounts.unshift('network')
    renderBills()

    const alert = await screen.findByRole('alert')
    expect(alert.textContent).toContain('เชื่อมต่อไม่ได้ กรุณาลองใหม่อีกครั้ง')

    fireEvent.click(within(alert).getByRole('button', { name: 'ลองอีกครั้ง' }))

    expect(await screen.findByRole('button', { name: 'ค่าน้ำ (demo)' })).toBeTruthy()
    expect(screen.queryByRole('alert')).toBeNull()
  })
})
