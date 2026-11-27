import { useCallback, useId } from 'react'
import type { Account, AccountKind } from '../lib/api'
import { useApi, useSession } from '../lib/session'
import { ErrorBanner } from './ErrorBanner'
import { useLoad } from './useLoad'

const KIND_LABELS: Record<AccountKind, string> = {
  user: 'นักศึกษา',
  merchant: 'ร้านค้า',
  biller: 'ผู้รับชำระบิล',
}

/** Consecutive runs of one kind, so grouping never reorders the API's list. */
function runsByKind(accounts: Account[]): Array<{ kind: AccountKind; accounts: Account[] }> {
  const runs: Array<{ kind: AccountKind; accounts: Account[] }> = []
  for (const account of accounts) {
    const last = runs.at(-1)
    if (last?.kind === account.kind) last.accounts.push(account)
    else runs.push({ kind: account.kind, accounts: [account] })
  }
  return runs
}

export function UserSwitcher() {
  const { userId, setUserId } = useSession()
  const api = useApi()
  const selectId = useId()
  const loadAccounts = useCallback(() => api.accounts(), [api])
  const { state, retry } = useLoad(loadAccounts)

  const accounts = state.status === 'ready' ? state.data : state.status === 'loading' ? state.stale : undefined
  const known = accounts?.some((a) => a.id === userId) ?? false

  return (
    <div className="user-switcher">
      <label htmlFor={selectId}>บัญชีที่ใช้งาน</label>
      <select id={selectId} value={userId} onChange={(e) => setUserId(e.target.value)}>
        {!known && <option value={userId}>{userId}</option>}
        {accounts &&
          runsByKind(accounts).map((run, i) => (
            <optgroup key={`${run.kind}-${i}`} label={KIND_LABELS[run.kind]}>
              {run.accounts.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name}
                </option>
              ))}
            </optgroup>
          ))}
      </select>
      {state.status === 'error' && <ErrorBanner error={state.error} onRetry={retry} />}
    </div>
  )
}
