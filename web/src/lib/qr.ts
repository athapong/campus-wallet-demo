import { isAccountId } from './api'
import { MAX_SATANG, type Satang } from './money'

export type QrPayload = { payeeId: string; amount?: Satang }
export type QrError = 'invalid' | 'wrong_scheme' | 'wrong_host' | 'missing_payee' | 'bad_payee' | 'bad_amount'
export type QrParse = { ok: true; value: QrPayload } | { ok: false; error: QrError }

const AMOUNT = /^[1-9][0-9]*$/

export function parseQr(raw: string): QrParse {
  let url: URL
  try {
    url = new URL(raw.trim())
  } catch {
    return { ok: false, error: 'invalid' }
  }

  if (url.protocol !== 'wallet:') return { ok: false, error: 'wrong_scheme' }
  if (url.host !== 'pay' || url.pathname !== '') return { ok: false, error: 'wrong_host' }

  const payees = url.searchParams.getAll('payee')
  if (payees.length === 0 || payees[0] === '') return { ok: false, error: 'missing_payee' }
  if (payees.length > 1 || !isAccountId(payees[0])) return { ok: false, error: 'bad_payee' }
  const payeeId = payees[0]

  const amounts = url.searchParams.getAll('amount')
  if (amounts.length === 0) return { ok: true, value: { payeeId } }

  const rawAmount = amounts[0]
  if (amounts.length > 1 || !AMOUNT.test(rawAmount) || rawAmount.length > String(MAX_SATANG).length) {
    return { ok: false, error: 'bad_amount' }
  }
  const amount = Number(rawAmount)
  if (amount > MAX_SATANG) return { ok: false, error: 'bad_amount' }
  return { ok: true, value: { payeeId, amount: amount as Satang } }
}

export const qrErrorMessages: Record<QrError, string> = {
  invalid: 'อ่าน QR ไม่ได้',
  wrong_scheme: 'QR นี้ไม่ใช่ QR สำหรับจ่ายเงิน',
  wrong_host: 'QR นี้ไม่ใช่ QR สำหรับจ่ายเงิน',
  missing_payee: 'QR นี้ไม่มีผู้รับเงิน',
  bad_payee: 'ผู้รับเงินใน QR ไม่ถูกต้อง',
  bad_amount: 'จำนวนเงินใน QR ไม่ถูกต้อง',
}
