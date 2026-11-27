import { describe, expect, it, vi } from 'vitest'
import { ApiError, createApiClient, errorMessage, type ApiErrorCode } from './api'
import { satang } from './money'

type Call = { url: string; method: string; headers: Headers; body: unknown }

function fakeFetch(status: number, body: unknown) {
  const calls: Call[] = []
  const fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    calls.push({
      url: String(input),
      method: init?.method ?? 'GET',
      headers: new Headers(init?.headers),
      body: init?.body === undefined ? undefined : JSON.parse(String(init.body)),
    })
    const text = typeof body === 'string' ? body : JSON.stringify(body)
    return new Response(text, { status, headers: { 'Content-Type': 'application/json' } })
  })
  return { fetch, calls }
}

async function errorOf(promise: Promise<unknown>): Promise<ApiError> {
  try {
    await promise
  } catch (err) {
    if (err instanceof ApiError) return err
    throw err
  }
  throw new Error('expected the call to fail')
}

describe('api client reads', () => {
  it('sends X-User-ID and parses GET /wallets/me', async () => {
    const { fetch, calls } = fakeFetch(200, {
      user_id: 'stu-002',
      balance: 125000,
      currency: 'THB',
      name: 'Demo Student B',
      kind: 'user',
    })
    const api = createApiClient({ userId: 'stu-002', fetch })

    await expect(api.wallet()).resolves.toEqual({
      userId: 'stu-002',
      balance: 125000,
      currency: 'THB',
      name: 'Demo Student B',
      kind: 'user',
    })
    expect(calls).toHaveLength(1)
    expect(calls[0].url).toBe('/api/wallets/me')
    expect(calls[0].method).toBe('GET')
    expect(calls[0].headers.get('X-User-ID')).toBe('stu-002')
    expect(calls[0].headers.get('Idempotency-Key')).toBeNull()
  })

  it('parses GET /transactions with the limit and a null top-up counterparty', async () => {
    const { fetch, calls } = fakeFetch(200, {
      items: [
        {
          id: 't2',
          type: 'payment',
          amount: -4500,
          counterparty: { id: 'bill-water', kind: 'biller', name: 'ค่าน้ำ (demo)' },
          created_at: '2026-11-27T10:24:00Z',
        },
        { id: 't1', type: 'topup', amount: 50000, counterparty: null, created_at: '2026-11-27T10:00:00Z' },
      ],
    })
    const api = createApiClient({ userId: 'stu-001', fetch })

    await expect(api.transactions(5)).resolves.toEqual([
      {
        id: 't2',
        type: 'payment',
        amount: -4500,
        counterparty: { id: 'bill-water', kind: 'biller', name: 'ค่าน้ำ (demo)' },
        createdAt: '2026-11-27T10:24:00Z',
      },
      { id: 't1', type: 'topup', amount: 50000, counterparty: null, createdAt: '2026-11-27T10:00:00Z' },
    ])
    expect(calls[0].url).toBe('/api/transactions?limit=5')
  })

  it('parses GET /accounts', async () => {
    const { fetch, calls } = fakeFetch(200, {
      items: [
        { id: 'stu-001', kind: 'user', name: 'Demo Student A' },
        { id: 'mer-canteen', kind: 'merchant', name: 'โรงอาหารกลาง (demo)' },
      ],
    })
    const api = createApiClient({ userId: 'stu-001', fetch })

    await expect(api.accounts()).resolves.toEqual([
      { id: 'stu-001', kind: 'user', name: 'Demo Student A' },
      { id: 'mer-canteen', kind: 'merchant', name: 'โรงอาหารกลาง (demo)' },
    ])
    expect(calls[0].url).toBe('/api/accounts')
  })

  it.each([
    ['a float balance', { user_id: 'stu-001', balance: 1.5, currency: 'THB', name: 'A', kind: 'user' }],
    ['a string balance', { user_id: 'stu-001', balance: '100', currency: 'THB', name: 'A', kind: 'user' }],
    ['another currency', { user_id: 'stu-001', balance: 100, currency: 'USD', name: 'A', kind: 'user' }],
    ['a missing user_id', { balance: 100, currency: 'THB', name: 'A', kind: 'user' }],
    ['an unknown kind', { user_id: 'stu-001', balance: 100, currency: 'THB', name: 'A', kind: 'system' }],
    ['a non-JSON body', 'oops'],
  ])('rejects a wallet with %s as bad_response', async (_name, body) => {
    const api = createApiClient({ userId: 'stu-001', fetch: fakeFetch(200, body).fetch })
    const err = await errorOf(api.wallet())
    expect(err.code).toBe('bad_response')
    expect(err.message).toBe('ได้รับข้อมูลไม่ถูกต้องจากระบบ')
  })

  it('rejects a transaction with an unknown type as bad_response', async () => {
    const api = createApiClient({
      userId: 'stu-001',
      fetch: fakeFetch(200, {
        items: [{ id: 't', type: 'refund', amount: 1, counterparty: null, created_at: '2026-11-27T10:00:00Z' }],
      }).fetch,
    })
    expect((await errorOf(api.transactions())).code).toBe('bad_response')
  })
})

describe('api client money commands', () => {
  it('posts a top-up with Idempotency-Key and parses the 201 body', async () => {
    const { fetch, calls } = fakeFetch(201, { transaction_id: 'tx-1', balance: 50000 })
    const api = createApiClient({ userId: 'stu-001', fetch })

    await expect(api.execute({ kind: 'topup', amount: satang(50000) }, 'key-1')).resolves.toEqual({
      transactionId: 'tx-1',
      balance: 50000,
    })
    expect(calls[0]).toMatchObject({ url: '/api/topups', method: 'POST', body: { amount: 50000 } })
    expect(calls[0].headers.get('X-User-ID')).toBe('stu-001')
    expect(calls[0].headers.get('Idempotency-Key')).toBe('key-1')
    expect(calls[0].headers.get('Content-Type')).toBe('application/json')
  })

  it('posts a transfer to /transfers', async () => {
    const { fetch, calls } = fakeFetch(201, { transaction_id: 'tx-2', balance: 35000 })
    const api = createApiClient({ userId: 'stu-001', fetch })

    await api.execute({ kind: 'transfer', toUserId: 'stu-002', amount: satang(15000) }, 'key-2')
    expect(calls[0]).toMatchObject({
      url: '/api/transfers',
      method: 'POST',
      body: { to_user_id: 'stu-002', amount: 15000 },
    })
  })

  it('posts a payment to /payments', async () => {
    const { fetch, calls } = fakeFetch(201, { transaction_id: 'tx-3', balance: 30500 })
    const api = createApiClient({ userId: 'stu-001', fetch })

    await api.execute({ kind: 'payment', payeeId: 'mer-canteen', amount: satang(4500) }, 'key-3')
    expect(calls[0]).toMatchObject({
      url: '/api/payments',
      method: 'POST',
      body: { payee_id: 'mer-canteen', amount: 4500 },
    })
  })

  it('maps 422 insufficient_funds to its Thai message', async () => {
    const api = createApiClient({
      userId: 'stu-001',
      fetch: fakeFetch(422, { error: 'insufficient_funds' }).fetch,
    })
    const err = await errorOf(api.execute({ kind: 'topup', amount: satang(1) }, 'k'))
    expect(err).toBeInstanceOf(ApiError)
    expect(err.code).toBe('insufficient_funds')
    expect(err.status).toBe(422)
    expect(err.message).toBe('ยอดเงินไม่เพียงพอ')
  })

  it.each([
    [400, 'invalid_request'],
    [400, 'invalid_amount'],
    [400, 'missing_idempotency_key'],
    [401, 'unauthenticated'],
    [404, 'not_found'],
    [409, 'idempotency_conflict'],
    [422, 'self_transfer'],
  ])('maps %i %s to its code', async (status, code) => {
    const api = createApiClient({ userId: 'stu-001', fetch: fakeFetch(status, { error: code }).fetch })
    const err = await errorOf(api.execute({ kind: 'topup', amount: satang(1) }, 'k'))
    expect(err.code).toBe(code)
    expect(err.status).toBe(status)
  })

  it('maps a 500 to internal', async () => {
    const api = createApiClient({ userId: 'stu-001', fetch: fakeFetch(500, { error: 'internal' }).fetch })
    const err = await errorOf(api.wallet())
    expect(err.code).toBe('internal')
    expect(err.message).toBe('ระบบขัดข้อง กรุณาลองใหม่อีกครั้ง')
  })

  it('maps an unknown 4xx code to internal', async () => {
    const api = createApiClient({ userId: 'stu-001', fetch: fakeFetch(418, { error: 'teapot' }).fetch })
    expect((await errorOf(api.wallet())).code).toBe('internal')
  })

  it('maps a rejected fetch to network', async () => {
    const fetch = vi.fn(async () => {
      throw new TypeError('Failed to fetch')
    })
    const api = createApiClient({ userId: 'stu-001', fetch })
    const err = await errorOf(api.wallet())
    expect(err.code).toBe('network')
    expect(err.status).toBe(0)
  })
})

describe('errorMessage', () => {
  it.each<[ApiErrorCode, string]>([
    ['invalid_request', 'คำขอไม่ถูกต้อง'],
    ['invalid_amount', 'จำนวนเงินไม่ถูกต้อง'],
    ['missing_idempotency_key', 'คำขอไม่สมบูรณ์ กรุณาลองใหม่'],
    ['unauthenticated', 'ไม่พบบัญชีนี้ กรุณาเลือกบัญชีใหม่'],
    ['not_found', 'ไม่พบผู้รับเงิน'],
    ['idempotency_conflict', 'รายการนี้ถูกส่งไปแล้วด้วยข้อมูลอื่น กรุณาเริ่มใหม่'],
    ['insufficient_funds', 'ยอดเงินไม่เพียงพอ'],
    ['self_transfer', 'โอนเงินให้ตัวเองไม่ได้'],
    ['internal', 'ระบบขัดข้อง กรุณาลองใหม่อีกครั้ง'],
    ['network', 'เชื่อมต่อไม่ได้ กรุณาลองใหม่อีกครั้ง'],
    ['bad_response', 'ได้รับข้อมูลไม่ถูกต้องจากระบบ'],
  ])('maps %s to %s', (code, message) => {
    expect(errorMessage(code)).toBe(message)
  })
})
