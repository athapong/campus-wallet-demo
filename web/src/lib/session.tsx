import { createContext, useCallback, useContext, useMemo, useState, type ReactNode } from 'react'
import { createApiClient, type ApiClient } from './api'

export const DEFAULT_USER_ID = 'stu-001'
export const SESSION_STORAGE_KEY = 'campus-wallet.user-id'

const ACCOUNT_ID = /^[a-z0-9-]{1,64}$/

type Session = { userId: string; setUserId: (id: string) => void; api: ApiClient }

const SessionContext = createContext<Session | null>(null)

function readStoredUserId(): string {
  try {
    const stored = localStorage.getItem(SESSION_STORAGE_KEY)
    return stored !== null && ACCOUNT_ID.test(stored) ? stored : DEFAULT_USER_ID
  } catch {
    return DEFAULT_USER_ID
  }
}

export function SessionProvider({ children }: { children: ReactNode }) {
  const [userId, setState] = useState(readStoredUserId)

  const setUserId = useCallback((id: string) => {
    setState(id)
    try {
      localStorage.setItem(SESSION_STORAGE_KEY, id)
    } catch {
      // Storage can be blocked (private mode); the session still works for this page.
    }
  }, [])

  const value = useMemo(() => ({ userId, setUserId, api: createApiClient({ userId }) }), [userId, setUserId])
  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>
}

// eslint-disable-next-line react-refresh/only-export-components
export function useSession(): Pick<Session, 'userId' | 'setUserId'> {
  const session = useContext(SessionContext)
  if (session === null) throw new Error('useSession must be used inside <SessionProvider>')
  return session
}

/** An API client that sends the current account as `X-User-ID`. */
// eslint-disable-next-line react-refresh/only-export-components
export function useApi(): ApiClient {
  const session = useContext(SessionContext)
  if (session === null) throw new Error('useApi must be used inside <SessionProvider>')
  return session.api
}
