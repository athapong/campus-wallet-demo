import { act, renderHook, waitFor } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { ApiError } from '../lib/api'
import { useLoad } from './useLoad'

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason: unknown) => void
  const promise = new Promise<T>((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

describe('useLoad', () => {
  it('starts loading and becomes ready with the data', async () => {
    const reply = deferred<number>()
    const load = () => reply.promise
    const { result } = renderHook(() => useLoad(load))

    expect(result.current.state).toEqual({ status: 'loading' })
    await act(async () => reply.resolve(30500))
    expect(result.current.state).toEqual({ status: 'ready', data: 30500 })
  })

  it('keeps an ApiError and turns any other failure into internal', async () => {
    const apiFailure = () => Promise.reject(new ApiError('insufficient_funds', 422))
    const { result: first } = renderHook(() => useLoad(apiFailure))
    await waitFor(() => expect(first.current.state.status).toBe('error'))
    expect(first.current.state).toMatchObject({ status: 'error', error: { code: 'insufficient_funds', status: 422 } })

    const crash = () => Promise.reject(new TypeError('boom'))
    const { result: second } = renderHook(() => useLoad(crash))
    await waitFor(() => expect(second.current.state.status).toBe('error'))
    const state = second.current.state
    expect(state.status === 'error' && state.error instanceof ApiError).toBe(true)
    expect(state).toMatchObject({ status: 'error', error: { code: 'internal', status: 0 } })
  })

  it('runs the load again on retry', async () => {
    let calls = 0
    const load = () => {
      calls += 1
      return calls === 1 ? Promise.reject(new ApiError('internal', 500)) : Promise.resolve('ok')
    }
    const { result } = renderHook(() => useLoad(load))
    await waitFor(() => expect(result.current.state.status).toBe('error'))

    act(() => result.current.retry())
    expect(result.current.state.status).toBe('loading')
    await waitFor(() => expect(result.current.state).toEqual({ status: 'ready', data: 'ok' }))
    expect(calls).toBe(2)
  })

  it('drops a late reply for the previous load and offers the last data as stale', async () => {
    const forA = deferred<string>()
    const forB = deferred<string>()
    const loadA0 = () => Promise.resolve('A0')
    const loadA = () => forA.promise
    const loadB = () => forB.promise
    const { result, rerender } = renderHook(({ load }) => useLoad(load), { initialProps: { load: loadA0 } })
    await waitFor(() => expect(result.current.state).toEqual({ status: 'ready', data: 'A0' }))

    rerender({ load: loadA })
    expect(result.current.state).toEqual({ status: 'loading', stale: 'A0' })

    rerender({ load: loadB })
    await act(async () => forB.resolve('B'))
    expect(result.current.state).toEqual({ status: 'ready', data: 'B' })

    await act(async () => forA.resolve('A-late'))
    expect(result.current.state).toEqual({ status: 'ready', data: 'B' })
  })
})
