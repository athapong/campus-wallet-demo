import { render, screen, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import type { Transaction } from '../lib/api'
import { satang } from '../lib/money'
import { TxList } from './TxList'
import { TxRow } from './TxRow'

const transferIn: Transaction = {
  id: 'tx-in',
  type: 'transfer_in',
  amount: satang(150000),
  counterparty: { id: 'stu-002', kind: 'user', name: 'Demo Student B' },
  createdAt: '2026-11-27T10:24:00Z',
}

const billPayment: Transaction = {
  id: 'tx-bill',
  type: 'payment',
  amount: satang(-4500),
  counterparty: { id: 'bill-water', kind: 'biller', name: 'ค่าน้ำ (demo)' },
  createdAt: '2026-11-27T11:00:00Z',
}

const topup: Transaction = {
  id: 'tx-topup',
  type: 'topup',
  amount: satang(50000),
  counterparty: null,
  createdAt: '2026-11-27T09:00:00Z',
}

function renderRow(tx: Transaction) {
  render(
    <ul>
      <TxRow tx={tx} />
    </ul>,
  )
  return screen.getByRole('listitem')
}

describe('TxRow', () => {
  it('shows an incoming transfer as a green +฿ 1,500.00 รับเงิน from the sender', () => {
    const row = renderRow(transferIn)
    const amount = within(row).getByText('+฿ 1,500.00')
    expect(amount.classList.contains('money-in')).toBe(true)
    expect(amount.classList.contains('money-out')).toBe(false)
    expect(within(row).getByText('รับเงิน')).toBeTruthy()
    expect(within(row).getByText('Demo Student B')).toBeTruthy()
    const time = within(row).getByText('27 พ.ย. 2026 17:24')
    expect(time.tagName).toBe('TIME')
    expect(time.getAttribute('datetime')).toBe('2026-11-27T10:24:00Z')
  })

  it('shows a biller payment as a red −฿ 45.00 labelled จ่ายบิล', () => {
    const row = renderRow(billPayment)
    const amount = within(row).getByText('−฿ 45.00')
    expect(amount.classList.contains('money-out')).toBe(true)
    expect(amount.classList.contains('money-in')).toBe(false)
    expect(within(row).getByText('จ่ายบิล')).toBeTruthy()
    expect(within(row).getByText('ค่าน้ำ (demo)')).toBeTruthy()
  })

  it('shows a top-up with no counterparty', () => {
    const row = renderRow(topup)
    expect(within(row).getByText('+฿ 500.00').classList.contains('money-in')).toBe(true)
    expect(within(row).getByText('เติมเงิน')).toBeTruthy()
    expect(row.textContent).toBe('เติมเงิน27 พ.ย. 2026 16:00+฿ 500.00')
  })
})

describe('TxList', () => {
  it('keeps the order it is given', () => {
    render(<TxList items={[billPayment, transferIn, topup]} />)
    const amounts = screen.getAllByRole('listitem').map((li) => li.querySelector('.money-in, .money-out')?.textContent)
    expect(amounts).toEqual(['−฿ 45.00', '+฿ 1,500.00', '+฿ 500.00'])
  })

  it('shows an empty state instead of an empty list', () => {
    render(<TxList items={[]} />)
    expect(screen.queryByRole('list')).toBeNull()
    expect(screen.getByText('ยังไม่มีรายการ')).toBeTruthy()
  })
})
