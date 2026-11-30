import { useId, useState } from 'react'
import { amountErrorMessages, parseBahtInput, type AmountParse } from '../lib/money'

type Props = {
  label: string
  value: string
  onChange: (raw: string, parsed: AmountParse) => void
  disabled?: boolean
}

/** A baht text field. Callers keep the raw text and receive the parsed satang on every change. */
export function AmountInput({ label, value, onChange, disabled }: Props) {
  const id = useId()
  const [touched, setTouched] = useState(false)
  const parsed = parseBahtInput(value)
  const showError = touched && !parsed.ok && parsed.error !== 'empty'

  return (
    <div className="amount-input">
      <label htmlFor={id}>{label}</label>
      <div className="amount-input-field">
        <span aria-hidden="true">฿</span>
        <input
          id={id}
          type="text"
          inputMode="decimal"
          autoComplete="off"
          placeholder="0.00"
          value={value}
          disabled={disabled}
          aria-invalid={showError}
          aria-describedby={showError ? `${id}-error` : undefined}
          onChange={(e) => onChange(e.target.value, parseBahtInput(e.target.value))}
          onBlur={() => setTouched(true)}
        />
      </div>
      {showError && (
        <p id={`${id}-error`} role="alert" className="field-error">
          {amountErrorMessages[parsed.error]}
        </p>
      )}
    </div>
  )
}
