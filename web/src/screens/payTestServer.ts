import { vi } from 'vitest'

export type Reply = { status: number; body: unknown }
/** A queued reply: a response, one that arrives later, or a dropped connection. */
export type Queued = Reply | Promise<Reply> | 'network'
export type SentPayment = { body: unknown; key: string | null; userId: string | null }

export const DIRECTORY = [
  { id: 'stu-001', kind: 'user', name: 'Demo Student A' },
  { id: 'stu-002', kind: 'user', name: 'Demo Student B' },
  { id: 'mer-canteen', kind: 'merchant', name: 'โรงอาหารกลาง (demo)' },
  { id: 'mer-bookstore', kind: 'merchant', name: 'ร้านหนังสือ (demo)' },
  { id: 'bill-water', kind: 'biller', name: 'ค่าน้ำ (demo)' },
  { id: 'bill-electric', kind: 'biller', name: 'ค่าไฟ (demo)' },
]

export const paid = (balance: number): Reply => ({ status: 201, body: { transaction_id: `tx-${balance}`, balance } })

/**
 * Stubs fetch. `/api/accounts` takes the next queued reply and repeats its last one;
 * `POST /api/payments` records the request and takes the next queued reply.
 */
export function stubPayServer() {
  const server = {
    accounts: [{ status: 200, body: { items: DIRECTORY } }] as Queued[],
    payments: [] as Queued[],
    sent: [] as SentPayment[],
  }
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      let next: Queued | undefined
      if (url === '/api/accounts') {
        next = server.accounts.length > 1 ? server.accounts.shift() : server.accounts[0]
      } else if (url === '/api/payments' && init?.method === 'POST') {
        const headers = new Headers(init.headers)
        server.sent.push({
          body: JSON.parse(String(init.body)),
          key: headers.get('Idempotency-Key'),
          userId: headers.get('X-User-ID'),
        })
        next = server.payments.shift()
      } else {
        throw new Error(`unexpected request ${init?.method ?? 'GET'} ${url}`)
      }
      if (next === undefined) throw new Error(`no reply queued for ${url}`)
      if (next === 'network') throw new TypeError('Failed to fetch')
      const { status, body } = await next
      return new Response(JSON.stringify(body), { status })
    }),
  )
  return server
}
