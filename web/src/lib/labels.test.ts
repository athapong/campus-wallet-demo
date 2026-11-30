import { describe, expect, it } from 'vitest'
import type { Transaction } from './api'
import { txLabel } from './labels'
import { satang } from './money'

function tx(
  type: Transaction['type'],
  amount: number,
  kind: 'user' | 'merchant' | 'biller' | null,
): Pick<Transaction, 'type' | 'amount' | 'counterparty'> {
  return {
    type,
    amount: satang(amount),
    counterparty: kind === null ? null : { id: 'x', kind, name: 'x' },
  }
}

describe('txLabel', () => {
  it.each([
    ['top-up', tx('topup', 50000, null), 'เติมเงิน'],
    ['incoming transfer', tx('transfer_in', 150000, 'user'), 'รับเงิน'],
    ['outgoing transfer', tx('transfer_out', -150000, 'user'), 'โอนเงิน'],
    ['payment to a merchant', tx('payment', -4500, 'merchant'), 'จ่ายเงิน'],
    ['payment to a biller', tx('payment', -4500, 'biller'), 'จ่ายบิล'],
    ['incoming payment from a user', tx('payment', 4500, 'user'), 'รับชำระ'],
    ['incoming payment from a merchant', tx('payment', 4500, 'merchant'), 'รับชำระ'],
  ])('labels a %s', (_name, input, expected) => {
    expect(txLabel(input)).toBe(expected)
  })
})
