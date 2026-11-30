import { act, render, renderHook } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { MoneyCommand } from './api'
import { satang } from './money'
import { SessionProvider, useSession } from './session'
import { newIdempotencyKey, useMoneyCommand } from './useMoneyCommand'

type Reply = { status: number; body: unknown }

let replies: Array<Reply | Promise<Reply>>
let sent: Array<{ url: string; key: string | null; userId: string | null }>

beforeEach(() => {
  localStorage.clear()
  replies = []
  sent = []
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const headers = new Headers(init?.headers)
      sent.push({ url: String(input), key: headers.get('Idempotency-Key'), userId: headers.get('X-User-ID') })
      const next = replies.shift()
      if (next === undefined) throw new Error('no reply queued')
      const { status, body } = await next
      return new Response(JSON.stringify(body), { status })
    }),
  )
})

afterEach(() => {
  vi.unstubAllGlobals()
})

const wrapper = ({ children }: { children: ReactNode }) => <SessionProvider>{children}</SessionProvider>

const ok = (balance: number): Reply => ({ status: 201, body: { transaction_id: `tx-${balance}`, balance } })
const transfer = (amount: number): MoneyCommand => ({ kind: 'transfer', toUserId: 'stu-002', amount: satang(amount) })

describe('useMoneyCommand', () => {
  it('reuses the key when retrying the same payload after a failure', async () => {
    replies.push({ status: 500, body: { error: 'internal' } }, ok(35000))
    const { result } = renderHook(() => useMoneyCommand(), { wrapper })

    await act(() => result.current.submit(transfer(15000)))
    expect(result.current.state).toMatchObject({ status: 'error', error: { code: 'internal' } })

    await act(() => result.current.submit(transfer(15000)))
    expect(result.current.state).toEqual({
      status: 'success',
      result: { transactionId: 'tx-35000', balance: 35000 },
    })

    expect(sent).toHaveLength(2)
    expect(sent[0].key).toMatch(/^[0-9a-f-]{36}$/)
    expect(sent[1].key).toBe(sent[0].key)
    expect(sent[0].userId).toBe('stu-001')
  })

  it('reuses the key when retrying after a network failure', async () => {
    replies.push(Promise.reject(new TypeError('Failed to fetch')), ok(1))
    const { result } = renderHook(() => useMoneyCommand(), { wrapper })

    await act(() => result.current.submit(transfer(1)))
    expect(result.current.state).toMatchObject({ status: 'error', error: { code: 'network' } })
    await act(() => result.current.submit(transfer(1)))

    expect(sent[1].key).toBe(sent[0].key)
  })

  it('rotates the key after a success, even for an identical payload', async () => {
    replies.push(ok(50000), ok(100000))
    const { result } = renderHook(() => useMoneyCommand(), { wrapper })

    await act(() => result.current.submit({ kind: 'topup', amount: satang(50000) }))
    await act(() => result.current.submit({ kind: 'topup', amount: satang(50000) }))

    expect(sent).toHaveLength(2)
    expect(sent[1].key).not.toBe(sent[0].key)
  })

  it('rotates the key when the payload changes after a failure', async () => {
    replies.push({ status: 422, body: { error: 'insufficient_funds' } }, ok(1000), ok(2000))
    const { result } = renderHook(() => useMoneyCommand(), { wrapper })

    await act(() => result.current.submit(transfer(500000)))
    expect(result.current.state).toMatchObject({
      status: 'error',
      error: { code: 'insufficient_funds', message: 'ยอดเงินไม่เพียงพอ' },
    })
    await act(() => result.current.submit(transfer(5000)))
    await act(() => result.current.submit({ kind: 'transfer', toUserId: 'stu-003', amount: satang(5000) }))

    expect(new Set(sent.map((s) => s.key)).size).toBe(3)
  })

  it('sends one request when submitted twice while in flight', async () => {
    let release: (reply: Reply) => void = () => {}
    replies.push(new Promise<Reply>((resolve) => (release = resolve)))
    const { result } = renderHook(() => useMoneyCommand(), { wrapper })

    let first: Promise<unknown> = Promise.resolve()
    let second: Promise<unknown> = Promise.resolve()
    act(() => {
      first = result.current.submit(transfer(15000))
      second = result.current.submit(transfer(15000))
    })
    expect(result.current.inFlight).toBe(true)
    expect(result.current.state).toEqual({ status: 'submitting' })

    await act(async () => {
      release(ok(35000))
      await Promise.all([first, second])
    })

    expect(sent).toHaveLength(1)
    expect(result.current.inFlight).toBe(false)
    expect(result.current.state).toMatchObject({ status: 'success' })
  })

  it('resolves submit with the result on success and null on failure', async () => {
    replies.push({ status: 404, body: { error: 'not_found' } }, ok(4500))
    const { result } = renderHook(() => useMoneyCommand(), { wrapper })

    let failed: unknown = 'unset'
    let succeeded: unknown = 'unset'
    await act(async () => {
      failed = await result.current.submit({ kind: 'payment', payeeId: 'nobody', amount: satang(4500) })
    })
    await act(async () => {
      succeeded = await result.current.submit({ kind: 'payment', payeeId: 'mer-canteen', amount: satang(4500) })
    })

    expect(failed).toBeNull()
    expect(succeeded).toEqual({ transactionId: 'tx-4500', balance: 4500 })
  })

  it('returns to idle on reset', async () => {
    replies.push({ status: 422, body: { error: 'self_transfer' } })
    const { result } = renderHook(() => useMoneyCommand(), { wrapper })

    await act(() => result.current.submit(transfer(1)))
    act(() => result.current.reset())

    expect(result.current.state).toEqual({ status: 'idle' })
  })
})

describe('useMoneyCommand keys outlive the screen', () => {
  it('reuses the key after the screen unmounts and remounts following a failure', async () => {
    replies.push({ status: 500, body: { error: 'internal' } }, ok(35000))
    let cmd: ReturnType<typeof useMoneyCommand> | null = null
    function Probe() {
      cmd = useMoneyCommand()
      return null
    }
    const tree = (shown: boolean) => <SessionProvider>{shown && <Probe />}</SessionProvider>
    const { rerender } = render(tree(true))

    await act(() => cmd!.submit(transfer(15000)))
    rerender(tree(false))
    cmd = null
    rerender(tree(true))
    await act(() => cmd!.submit(transfer(15000)))

    expect(sent).toHaveLength(2)
    expect(sent[1].key).toBe(sent[0].key)
  })

  it('reuses the key when the payload is edited and then changed back before a success', async () => {
    replies.push(
      Promise.reject(new TypeError('Failed to fetch')),
      { status: 422, body: { error: 'insufficient_funds' } },
      ok(1),
    )
    const { result } = renderHook(() => useMoneyCommand(), { wrapper })

    await act(() => result.current.submit(transfer(15000)))
    await act(() => result.current.submit(transfer(20000)))
    await act(() => result.current.submit(transfer(15000)))

    expect(sent.map((s) => s.key)).toEqual([sent[0].key, sent[1].key, sent[0].key])
    expect(sent[1].key).not.toBe(sent[0].key)
  })
})

describe('newIdempotencyKey', () => {
  const UUID_V4 = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/

  it('gives a fresh v4 UUID each call', () => {
    const a = newIdempotencyKey()
    expect(a).toMatch(UUID_V4)
    expect(newIdempotencyKey()).not.toBe(a)
  })

  it('falls back to getRandomValues outside a secure context', () => {
    const real = globalThis.crypto
    vi.stubGlobal('crypto', { getRandomValues: real.getRandomValues.bind(real) })
    const a = newIdempotencyKey()
    expect(a).toMatch(UUID_V4)
    expect(newIdempotencyKey()).not.toBe(a)
  })
})

describe('useMoneyCommand across accounts', () => {
  it('uses a new key when the account changes between attempts', async () => {
    replies.push({ status: 500, body: { error: 'internal' } }, ok(1))
    const { result } = renderHook(() => ({ cmd: useMoneyCommand(), session: useSession() }), { wrapper })

    await act(() => result.current.cmd.submit(transfer(1)))
    act(() => result.current.session.setUserId('stu-003'))
    await act(() => result.current.cmd.submit(transfer(1)))

    expect(sent.map((s) => s.userId)).toEqual(['stu-001', 'stu-003'])
    expect(sent[1].key).not.toBe(sent[0].key)
  })
})
