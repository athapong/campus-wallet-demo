import { formatBaht, type Satang } from '../lib/money'

type Props = {
  amounts: readonly Satang[]
  selected: Satang | null
  onSelect: (amount: Satang) => void
  disabled?: boolean
}

function chipLabel(amount: Satang): string {
  return formatBaht(amount).replace('฿ ', '฿').replace(/\.00$/, '')
}

export function PresetAmounts({ amounts, selected, onSelect, disabled }: Props) {
  return (
    <div className="mf-presets" role="group" aria-label="จำนวนเงินที่ใช้บ่อย">
      {amounts.map((amount) => (
        <button
          key={amount}
          type="button"
          className="mf-chip"
          aria-pressed={selected === amount}
          disabled={disabled}
          onClick={() => onSelect(amount)}
        >
          {chipLabel(amount)}
        </button>
      ))}
    </div>
  )
}
