declare const satangBrand: unique symbol

/** An integer count of satang (1 baht = 100 satang). Signed in history, positive in commands. */
export type Satang = number & { readonly [satangBrand]: true }

/** The largest amount one command may move: ฿1,000,000 (design.md section 2). */
export const MAX_SATANG = 100_000_000 as Satang

export function satang(value: number): Satang {
  if (!Number.isSafeInteger(value)) {
    throw new RangeError(`not an integer satang amount: ${value}`)
  }
  return value as Satang
}

const MINUS = '−'

function bahtDigits(amount: Satang): string {
  const digits = String(Math.abs(amount)).padStart(3, '0')
  const whole = digits.slice(0, -2).replace(/\B(?=(\d{3})+(?!\d))/g, ',')
  return `฿ ${whole}.${digits.slice(-2)}`
}

/** `1245000` gives `฿ 12,450.00`. Integer and string math only. */
export function formatBaht(amount: Satang): string {
  return amount < 0 ? MINUS + bahtDigits(amount) : bahtDigits(amount)
}

/** `150000` gives `+฿ 1,500.00`, `-4500` gives `−฿ 45.00` (U+2212). */
export function formatSigned(amount: Satang): string {
  if (amount > 0) return '+' + bahtDigits(amount)
  return formatBaht(amount)
}

export type AmountError = 'empty' | 'format' | 'decimals' | 'zero' | 'too_large'
export type AmountParse = { ok: true; value: Satang } | { ok: false; error: AmountError }

const PLAIN = /^(\d+)(?:\.(\d+))?$/
const GROUPED = /^(\d{1,3}(?:,\d{3})+)(?:\.(\d+))?$/

/**
 * Parses what a person types as baht ("12.5", "1,000") into satang.
 * Rejects more than two decimals, zero, signs, exponents and anything above MAX_SATANG.
 */
export function parseBahtInput(raw: string): AmountParse {
  const text = raw.trim()
  if (text === '') return { ok: false, error: 'empty' }

  const match = PLAIN.exec(text) ?? GROUPED.exec(text)
  if (!match) return { ok: false, error: 'format' }

  const whole = match[1].replaceAll(',', '').replace(/^0+(?=\d)/, '')
  const fraction = match[2] ?? ''
  if (fraction.length > 2) return { ok: false, error: 'decimals' }

  if (whole.length > String(MAX_SATANG).length - 2) return { ok: false, error: 'too_large' }

  const value = Number(whole + fraction.padEnd(2, '0'))
  if (value === 0) return { ok: false, error: 'zero' }
  if (value > MAX_SATANG) return { ok: false, error: 'too_large' }
  return { ok: true, value: value as Satang }
}

export const amountErrorMessages: Record<AmountError, string> = {
  empty: 'กรุณาใส่จำนวนเงิน',
  format: 'กรุณาใส่จำนวนเงินเป็นตัวเลข',
  decimals: 'ใส่ทศนิยมได้ไม่เกิน 2 ตำแหน่ง',
  zero: 'จำนวนเงินต้องมากกว่า 0',
  too_large: `จำนวนเงินต้องไม่เกิน ${formatBaht(MAX_SATANG)}`,
}
