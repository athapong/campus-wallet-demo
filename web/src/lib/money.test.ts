import { describe, expect, it } from 'vitest'
import { MAX_SATANG, formatBaht, formatSigned, parseBahtInput, satang } from './money'

describe('formatBaht', () => {
  it.each([
    [1245000, '฿ 12,450.00'],
    [0, '฿ 0.00'],
    [1, '฿ 0.01'],
    [99, '฿ 0.99'],
    [100, '฿ 1.00'],
    [4500, '฿ 45.00'],
    [100000, '฿ 1,000.00'],
    [123456789, '฿ 1,234,567.89'],
    [MAX_SATANG, '฿ 1,000,000.00'],
  ])('formats %i satang as %s', (amount, expected) => {
    expect(formatBaht(satang(amount))).toBe(expected)
  })

  it('formats a negative amount with a minus sign', () => {
    expect(formatBaht(satang(-4500))).toBe('−฿ 45.00')
  })
})

describe('formatSigned', () => {
  it.each([
    [150000, '+฿ 1,500.00'],
    [-4500, '−฿ 45.00'],
    [1, '+฿ 0.01'],
    [-1, '−฿ 0.01'],
    [0, '฿ 0.00'],
  ])('formats %i satang as %s', (amount, expected) => {
    expect(formatSigned(satang(amount))).toBe(expected)
  })

  it('uses U+2212 MINUS SIGN, not a hyphen', () => {
    expect(formatSigned(satang(-4500)).codePointAt(0)).toBe(0x2212)
  })
})

describe('satang', () => {
  it.each([1.5, Number.NaN, Number.POSITIVE_INFINITY, 2 ** 53])('rejects %s', (value) => {
    expect(() => satang(value)).toThrow(RangeError)
  })
})

describe('parseBahtInput', () => {
  it.each([
    ['12.5', 1250],
    ['0.01', 1],
    ['1,000', 100000],
    ['12', 1200],
    ['12.50', 1250],
    ['  45  ', 4500],
    ['1,000.75', 100075],
    ['1000000', 100000000],
    ['1,000,000.00', 100000000],
    ['007', 700],
  ])('parses %j as %i satang', (raw, expected) => {
    expect(parseBahtInput(raw)).toEqual({ ok: true, value: expected })
  })

  it.each([
    ['', 'empty'],
    ['   ', 'empty'],
    ['abc', 'format'],
    ['-1', 'format'],
    ['+1', 'format'],
    ['1e3', 'format'],
    ['0x10', 'format'],
    ['12.', 'format'],
    ['.5', 'format'],
    ['1,00', 'format'],
    ['10,00.5', 'format'],
    ['1 000', 'format'],
    ['๑๒', 'format'],
    ['12.345', 'decimals'],
    ['0.001', 'decimals'],
    ['0', 'zero'],
    ['0.00', 'zero'],
    ['1000000.01', 'too_large'],
    ['2,000,000', 'too_large'],
    ['99999999999999999999', 'too_large'],
  ])('rejects %j with %s', (raw, error) => {
    expect(parseBahtInput(raw)).toEqual({ ok: false, error })
  })
})
