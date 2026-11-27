import type { AccountKind, Transaction, TxType } from './api'

type Rule = { type: TxType; sign: 'in' | 'out'; kind?: AccountKind; label: string }

/** First match wins; a rule without `kind` matches any counterparty. */
const RULES: readonly Rule[] = [
  { type: 'topup', sign: 'in', label: 'เติมเงิน' },
  { type: 'transfer_in', sign: 'in', label: 'รับเงิน' },
  { type: 'transfer_out', sign: 'out', label: 'โอนเงิน' },
  { type: 'payment', sign: 'out', kind: 'biller', label: 'จ่ายบิล' },
  { type: 'payment', sign: 'out', label: 'จ่ายเงิน' },
  { type: 'payment', sign: 'in', label: 'รับชำระ' },
]

export function txLabel(tx: Pick<Transaction, 'type' | 'amount' | 'counterparty'>): string {
  const sign = tx.amount < 0 ? 'out' : 'in'
  const rule = RULES.find(
    (r) => r.type === tx.type && r.sign === sign && (r.kind === undefined || r.kind === tx.counterparty?.kind),
  )
  return rule?.label ?? 'รายการ'
}
