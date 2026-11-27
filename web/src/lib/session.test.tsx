import { act, renderHook } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { DEFAULT_USER_ID, SESSION_STORAGE_KEY, SessionProvider, useApi, useSession } from './session'

const wrapper = ({ children }: { children: ReactNode }) => <SessionProvider>{children}</SessionProvider>

beforeEach(() => {
  localStorage.clear()
})

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

describe('session', () => {
  it('defaults to stu-001', () => {
    const { result } = renderHook(() => useSession(), { wrapper })
    expect(DEFAULT_USER_ID).toBe('stu-001')
    expect(result.current.userId).toBe('stu-001')
  })

  it('restores the stored account', () => {
    localStorage.setItem(SESSION_STORAGE_KEY, 'mer-canteen')
    const { result } = renderHook(() => useSession(), { wrapper })
    expect(result.current.userId).toBe('mer-canteen')
  })

  it('ignores a malformed stored value', () => {
    localStorage.setItem(SESSION_STORAGE_KEY, '  <script>  ')
    const { result } = renderHook(() => useSession(), { wrapper })
    expect(result.current.userId).toBe('stu-001')
  })

  it('switches and persists the account', () => {
    const { result } = renderHook(() => useSession(), { wrapper })
    act(() => result.current.setUserId('bill-water'))
    expect(result.current.userId).toBe('bill-water')
    expect(localStorage.getItem(SESSION_STORAGE_KEY)).toBe('bill-water')
  })

  it.each(['', 'STU-001', 'stu 001', 'x'.repeat(65)])('ignores switching to the malformed id %j', (bad) => {
    const { result } = renderHook(() => useSession(), { wrapper })
    act(() => result.current.setUserId('stu-002'))
    act(() => result.current.setUserId(bad))
    expect(result.current.userId).toBe('stu-002')
    expect(localStorage.getItem(SESSION_STORAGE_KEY)).toBe('stu-002')
  })

  it('keeps working when localStorage throws', () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new DOMException('blocked', 'SecurityError')
    })
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new DOMException('blocked', 'SecurityError')
    })
    const { result } = renderHook(() => useSession(), { wrapper })
    expect(result.current.userId).toBe('stu-001')
    act(() => result.current.setUserId('stu-003'))
    expect(result.current.userId).toBe('stu-003')
  })

  it('gives an api client that sends the current account', async () => {
    const fetch = vi.fn(
      async () =>
        new Response(JSON.stringify({ user_id: 'stu-002', balance: 0, currency: 'THB', name: 'B', kind: 'user' })),
    )
    vi.stubGlobal('fetch', fetch)
    const { result } = renderHook(() => ({ session: useSession(), api: useApi() }), { wrapper })

    act(() => result.current.session.setUserId('stu-002'))
    await result.current.api.wallet()

    const init = fetch.mock.calls[0] as unknown as [string, RequestInit]
    expect(new Headers(init[1].headers).get('X-User-ID')).toBe('stu-002')
  })

  it('throws outside the provider', () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    expect(() => renderHook(() => useSession())).toThrow('useSession must be used inside <SessionProvider>')
  })
})
