import { useId } from 'react'
import type { Account } from '../lib/api'

type Props = {
  accounts: readonly Account[]
  currentUserId: string
  value: string | null
  onChange: (id: string) => void
  disabled?: boolean
}

export function RecipientPicker({ accounts, currentUserId, value, onChange, disabled }: Props) {
  const name = useId()
  const recipients = accounts.filter((a) => a.kind === 'user' && a.id !== currentUserId)

  return (
    <fieldset className="mf-picker" disabled={disabled}>
      <legend>ผู้รับเงิน</legend>
      {recipients.map((account) => (
        <label key={account.id} className="mf-picker-option">
          <input
            type="radio"
            name={name}
            value={account.id}
            checked={value === account.id}
            onChange={() => onChange(account.id)}
          />
          <span className="mf-picker-name">{account.name}</span>
          <span className="muted">{account.id}</span>
        </label>
      ))}
    </fieldset>
  )
}
