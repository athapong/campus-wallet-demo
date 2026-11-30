import { useCallback, useEffect, useState } from 'react'
import { ApiError } from '../lib/api'

export type Load<T> = { status: 'loading'; stale?: T } | { status: 'ready'; data: T } | { status: 'error'; error: ApiError }

type Outcome<T> = { ok: true; data: T } | { ok: false; error: ApiError }
type Entry<T> = { load: () => Promise<T>; attempt: number; outcome: Outcome<T> }

function toApiError(error: unknown): ApiError {
  return error instanceof ApiError ? error : new ApiError('internal', 0)
}

/** Runs `load` whenever its identity changes or `retry` is called; replies for an older `load` are dropped. */
export function useLoad<T>(load: () => Promise<T>): { state: Load<T>; retry: () => void } {
  const [attempt, setAttempt] = useState(0)
  const [entry, setEntry] = useState<Entry<T> | null>(null)

  useEffect(() => {
    let live = true
    const settle = (outcome: Outcome<T>) => {
      if (live) setEntry({ load, attempt, outcome })
    }
    new Promise<T>((resolve) => resolve(load())).then(
      (data) => settle({ ok: true, data }),
      (error: unknown) => settle({ ok: false, error: toApiError(error) }),
    )
    return () => {
      live = false
    }
  }, [load, attempt])

  const retry = useCallback(() => setAttempt((n) => n + 1), [])

  let state: Load<T>
  if (entry === null) {
    state = { status: 'loading' }
  } else if (entry.load !== load || entry.attempt !== attempt) {
    state = entry.outcome.ok ? { status: 'loading', stale: entry.outcome.data } : { status: 'loading' }
  } else {
    state = entry.outcome.ok ? { status: 'ready', data: entry.outcome.data } : { status: 'error', error: entry.outcome.error }
  }
  return { state, retry }
}
