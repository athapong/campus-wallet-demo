import { describe, expect, it } from 'vitest'
import { parseQr } from './qr'

describe('parseQr', () => {
  it.each([
    ['wallet://pay?payee=mer-canteen&amount=4500', { payeeId: 'mer-canteen', amount: 4500 }],
    ['wallet://pay?payee=bill-water', { payeeId: 'bill-water' }],
    ['  wallet://pay?amount=1&payee=mer-bookstore  ', { payeeId: 'mer-bookstore', amount: 1 }],
    ['wallet://pay?payee=mer-canteen&amount=100000000', { payeeId: 'mer-canteen', amount: 100000000 }],
  ])('parses %j', (raw, expected) => {
    expect(parseQr(raw)).toEqual({ ok: true, value: expected })
  })

  it.each([
    ['', 'invalid'],
    ['not a qr', 'invalid'],
    ['https://pay?payee=mer-canteen', 'wrong_scheme'],
    ['http://example.com/pay?payee=mer-canteen', 'wrong_scheme'],
    ['wallet://send?payee=mer-canteen', 'wrong_host'],
    ['wallet:pay?payee=mer-canteen', 'wrong_host'],
    ['wallet://pay/extra?payee=mer-canteen', 'wrong_host'],
    ['wallet://pay', 'missing_payee'],
    ['wallet://pay?payee=', 'missing_payee'],
    ['wallet://pay?amount=4500', 'missing_payee'],
    ['wallet://pay?payee=%20%20', 'bad_payee'],
    ['wallet://pay?payee=MER-CANTEEN', 'bad_payee'],
    ['wallet://pay?payee=mer_canteen', 'bad_payee'],
    [`wallet://pay?payee=${'a'.repeat(65)}`, 'bad_payee'],
    ['wallet://pay?payee=mer-canteen&payee=stu-002&amount=1', 'bad_payee'],
    ['wallet://pay?payee=mer-canteen&amount=1&amount=999', 'bad_amount'],
    ['wallet://pay?payee=mer-canteen&amount=1.5', 'bad_amount'],
    ['wallet://pay?payee=mer-canteen&amount=', 'bad_amount'],
    ['wallet://pay?payee=mer-canteen&amount=0', 'bad_amount'],
    ['wallet://pay?payee=mer-canteen&amount=-1', 'bad_amount'],
    ['wallet://pay?payee=mer-canteen&amount=1e3', 'bad_amount'],
    ['wallet://pay?payee=mer-canteen&amount=0x10', 'bad_amount'],
    ['wallet://pay?payee=mer-canteen&amount=045', 'bad_amount'],
    ['wallet://pay?payee=mer-canteen&amount=45.00', 'bad_amount'],
    ['wallet://pay?payee=mer-canteen&amount=100000001', 'bad_amount'],
    ['wallet://pay?payee=mer-canteen&amount=99999999999999999999', 'bad_amount'],
  ])('rejects %j with %s', (raw, error) => {
    expect(parseQr(raw)).toEqual({ ok: false, error })
  })
})
