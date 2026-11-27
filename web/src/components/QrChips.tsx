import { formatBaht } from '../lib/money'
import { parseQr } from '../lib/qr'

const DEMO_QRS = [
  'wallet://pay?payee=mer-canteen&amount=4500',
  'wallet://pay?payee=mer-bookstore',
  'wallet://pay?payee=bill-water',
  'wallet://pay?payee=bill-electric',
]

const DEMO_CHIPS = DEMO_QRS.flatMap((qr) => {
  const parsed = parseQr(qr)
  return parsed.ok ? [{ qr, ...parsed.value }] : []
})

type Props = {
  names: ReadonlyMap<string, string>
  onPick: (qr: string) => void
}

export function QrChips({ names, onPick }: Props) {
  return (
    <div className="pay-chips">
      <h2 className="pay-subheading">QR ตัวอย่าง</h2>
      <div className="pay-chip-row">
        {DEMO_CHIPS.map((chip) => (
          <button key={chip.qr} type="button" className="pay-chip" onClick={() => onPick(chip.qr)}>
            <span>{names.get(chip.payeeId) ?? chip.payeeId}</span>
            {chip.amount !== undefined && <span className="pay-chip-amount">{formatBaht(chip.amount)}</span>}
          </button>
        ))}
      </div>
    </div>
  )
}
