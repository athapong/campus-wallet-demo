import { describe, expect, it } from 'vitest'
import { formatDateTime } from './time'

describe('formatDateTime', () => {
  it.each([
    ['2026-11-27T10:24:00Z', '27 พ.ย. 2026 17:24'],
    ['2026-12-31T17:05:00Z', '1 ม.ค. 2027 00:05'],
  ])('shows %s in Asia/Bangkok on the Gregorian calendar', (iso, expected) => {
    expect(formatDateTime(iso)).toBe(expected)
  })

  it('returns the raw string when it is not a date', () => {
    expect(formatDateTime('yesterday')).toBe('yesterday')
  })
})
