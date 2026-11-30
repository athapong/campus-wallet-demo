import { fireEvent, render, screen } from '@testing-library/react'
import { useState } from 'react'
import { describe, expect, it, vi } from 'vitest'
import { ApiError } from '../lib/api'
import type { AmountParse } from '../lib/money'
import { AmountInput } from './AmountInput'
import { ErrorBanner } from './ErrorBanner'

function AmountHarness({ onAmount }: { onAmount: (parsed: AmountParse) => void }) {
  const [value, setValue] = useState('')
  return (
    <AmountInput
      label="จำนวนเงิน"
      value={value}
      onChange={(raw, parsed) => {
        setValue(raw)
        onAmount(parsed)
      }}
    />
  )
}

describe('AmountInput', () => {
  it('yields satang for a valid baht amount', () => {
    const onAmount = vi.fn()
    render(<AmountHarness onAmount={onAmount} />)
    const input = screen.getByLabelText('จำนวนเงิน')

    fireEvent.change(input, { target: { value: '12.5' } })

    expect(onAmount).toHaveBeenLastCalledWith({ ok: true, value: 1250 })
    expect((input as HTMLInputElement).value).toBe('12.5')
    expect(input.getAttribute('aria-invalid')).toBe('false')
    expect(input.getAttribute('inputmode')).toBe('decimal')
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it('shows a Thai message for an invalid amount after blur', () => {
    const onAmount = vi.fn()
    render(<AmountHarness onAmount={onAmount} />)
    const input = screen.getByLabelText('จำนวนเงิน')

    fireEvent.change(input, { target: { value: '12.345' } })
    expect(screen.queryByRole('alert')).toBeNull()
    fireEvent.blur(input)

    expect(onAmount).toHaveBeenLastCalledWith({ ok: false, error: 'decimals' })
    expect(screen.getByRole('alert').textContent).toBe('ใส่ทศนิยมได้ไม่เกิน 2 ตำแหน่ง')
    expect(input.getAttribute('aria-invalid')).toBe('true')
  })

  it.each([
    ['0', 'จำนวนเงินต้องมากกว่า 0'],
    ['abc', 'กรุณาใส่จำนวนเงินเป็นตัวเลข'],
    ['2000000', 'จำนวนเงินต้องไม่เกิน ฿ 1,000,000.00'],
  ])('explains %j', (raw, message) => {
    render(<AmountHarness onAmount={() => {}} />)
    const input = screen.getByLabelText('จำนวนเงิน')
    fireEvent.change(input, { target: { value: raw } })
    fireEvent.blur(input)
    expect(screen.getByRole('alert').textContent).toBe(message)
  })

  it('does not complain about an untouched empty field', () => {
    render(<AmountHarness onAmount={() => {}} />)
    fireEvent.blur(screen.getByLabelText('จำนวนเงิน'))
    expect(screen.queryByRole('alert')).toBeNull()
  })
})

describe('ErrorBanner', () => {
  it('renders nothing without an error', () => {
    const { container } = render(<ErrorBanner error={null} />)
    expect(container.innerHTML).toBe('')
  })

  it('shows the Thai message of an ApiError', () => {
    render(<ErrorBanner error={new ApiError('insufficient_funds', 422)} />)
    expect(screen.getByRole('alert').textContent).toBe('ยอดเงินไม่เพียงพอ')
  })

  it('shows a plain string', () => {
    render(<ErrorBanner error="QR ไม่ถูกต้อง" />)
    expect(screen.getByRole('alert').textContent).toBe('QR ไม่ถูกต้อง')
  })

  it('offers a retry button when given one', () => {
    const onRetry = vi.fn()
    render(<ErrorBanner error={new ApiError('network', 0)} onRetry={onRetry} />)
    fireEvent.click(screen.getByRole('button', { name: 'ลองอีกครั้ง' }))
    expect(onRetry).toHaveBeenCalledTimes(1)
    expect(screen.getByRole('alert').textContent).toContain('เชื่อมต่อไม่ได้ กรุณาลองใหม่อีกครั้ง')
  })
})
