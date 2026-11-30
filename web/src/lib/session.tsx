import { createContext, useCallback, useContext, useMemo, useState, type ReactNode } from 'react'
import { createApiClient, isAccountId, type ApiClient } from './api'

export const DEFAULT_USER_ID = 'stu-001'
export const SESSION_STORAGE_KEY = 'campus-wallet.user-id'

type Session = {
  userId: string
  setUserId: (id: string) => void
  api: ApiClient
  /** Payload to Idempotency-Key for money commands not yet known to have succeeded. Outlives any one screen. */
  unresolvedKeys: Map<string, string>
}

const SessionContext = createContext<Session | null>(null)

function readStoredUserId(): string {
  try {
    const stored = localStorage.getItem(SESSION_STORAGE_KEY)
    return stored !== null && isAccountId(stored) ? stored : DEFAULT_USER_ID
  } catch {
    return DEFAULT_USER_ID
  }
}

export function SessionProvider({ children }: { children: ReactNode }) {
  const [userId, setState] = useState(readStoredUserId)
  const [unresolvedKeys] = useState(() => new Map<string, string>())

  const setUserId = useCallback((id: string) => {
    if (!isAccountId(id)) return
    setState(id)
    try {
      localStorage.setItem(SESSION_STORAGE_KEY, id)
    } catch {
      // Storage can be blocked (private mode); the session still works for this page.
    }
  }, [])

  const value = useMemo(
    () => ({ userId, setUserId, api: createApiClient({ userId }), unresolvedKeys }),
    [userId, setUserId, unresolvedKeys],
  )
  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>
}

function useSessionContext(hook: string): Session {
  const session = useContext(SessionContext)
  if (session === null) throw new Error(`${hook} must be used inside <SessionProvider>`)
  return session
}

// eslint-disable-next-line react-refresh/only-export-components
export function useSession(): Pick<Session, 'userId' | 'setUserId'> {
  return useSessionContext('useSession')
}

// eslint-disable-next-line react-refresh/only-export-components
export function useApi(): ApiClient {
  return useSessionContext('useApi').api
}

// eslint-disable-next-line react-refresh/only-export-components
export function useUnresolvedKeys(): Map<string, string> {
  return useSessionContext('useUnresolvedKeys').unresolvedKeys
}
