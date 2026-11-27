import type { Account } from '../lib/api'

type Props = {
  billers: Account[]
  onSelect: (biller: Account) => void
}

export function BillerList({ billers, onSelect }: Props) {
  return (
    <ul aria-label="ผู้ให้บริการ" className="pay-billers">
      {billers.map((biller) => (
        <li key={biller.id}>
          <button type="button" className="pay-biller" onClick={() => onSelect(biller)}>
            {biller.name}
          </button>
        </li>
      ))}
    </ul>
  )
}
