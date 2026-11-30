import { useCallback, useRef, useState } from 'react'
import { ApiError, type MoneyCommand, type MoneyResult } from './api'
import { useApi, useSession, useUnresolvedKeys } from './session'

export type MoneyCommandState =
  | { status: 'idle' }
  | { status: 'submitting' }
  | { status: 'success'; result: MoneyResult }
  | { status: 'error'; error: ApiError }

/** A v4 UUID. `crypto.randomUUID` only exists in secure contexts, so plain-HTTP LAN hosts use getRandomValues. */
export function newIdempotencyKey(): string {
  if (typeof crypto.randomUUID === 'function') return crypto.randomUUID()
  const bytes = crypto.getRandomValues(new Uint8Array(16))
  bytes[6] = (bytes[6] & 0x0f) | 0x40
  bytes[8] = (bytes[8] & 0x3f) | 0x80
  const hex = Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('')
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`
}

function payloadOf(userId: string, command: MoneyCommand): string {
  const counterparty = command.kind === 'transfer' ? command.toUserId : command.kind === 'payment' ? command.payeeId : ''
  return JSON.stringify([userId, command.kind, counterparty, command.amount])
}

/**
 * Runs one money command and owns its Idempotency-Key: one key per intent, the same key
 * when the same payload is retried, a new key after a success or once the payload changes.
 * A payload whose outcome is unknown keeps its key for the whole session, across screens
 * and edits, so a request that committed without a reply is replayed instead of repeated.
 */
export function useMoneyCommand() {
  const api = useApi()
  const { userId } = useSession()
  const unresolvedKeys = useUnresolvedKeys()
  const [state, setState] = useState<MoneyCommandState>({ status: 'idle' })
  const inFlight = useRef(false)

  const submit = useCallback(
    async (command: MoneyCommand): Promise<MoneyResult | null> => {
      if (inFlight.current) return null
      inFlight.current = true

      const payload = payloadOf(userId, command)
      const key = unresolvedKeys.get(payload) ?? newIdempotencyKey()
      unresolvedKeys.set(payload, key)
      setState({ status: 'submitting' })

      try {
        const result = await api.execute(command, key)
        unresolvedKeys.delete(payload)
        setState({ status: 'success', result })
        return result
      } catch (err) {
        const error = err instanceof ApiError ? err : new ApiError('internal', 0)
        setState({ status: 'error', error })
        return null
      } finally {
        inFlight.current = false
      }
    },
    [api, userId, unresolvedKeys],
  )

  const reset = useCallback(() => setState({ status: 'idle' }), [])

  return { submit, reset, state, inFlight: state.status === 'submitting' }
}
