import { MAX_SATANG, type Satang } from './money'

export type QrPayload = { payeeId: string; amount?: Satang }
export type QrError = 'invalid' | 'wrong_scheme' | 'wrong_host' | 'missing_payee' | 'bad_amount'
export type QrParse = { ok: true; value: QrPayload } | { ok: false; error: QrError }

const AMOUNT = /^[1-9][0-9]*$/

/** Parses `wallet://pay?payee=<id>&amount=<satang>`; `amount` is optional. */
export function parseQr(raw: string): QrParse {
  let url: URL
  try {
    url = new URL(raw.trim())
  } catch {
    return { ok: false, error: 'invalid' }
  }

  if (url.protocol !== 'wallet:') return { ok: false, error: 'wrong_scheme' }
  if (url.host !== 'pay' || url.pathname !== '') return { ok: false, error: 'wrong_host' }

  const payeeId = url.searchParams.get('payee')
  if (!payeeId) return { ok: false, error: 'missing_payee' }

  const rawAmount = url.searchParams.get('amount')
  if (rawAmount === null) return { ok: true, value: { payeeId } }

  if (!AMOUNT.test(rawAmount) || rawAmount.length > String(MAX_SATANG).length) {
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
  bad_amount: 'จำนวนเงินใน QR ไม่ถูกต้อง',
}
