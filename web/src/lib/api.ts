import type { Satang } from './money'

const ACCOUNT_ID = /^[a-z0-9-]{1,64}$/

export function isAccountId(value: string): boolean {
  return ACCOUNT_ID.test(value)
}

export type AccountKind = 'user' | 'merchant' | 'biller'
export type Account = { id: string; kind: AccountKind; name: string }
export type Wallet = { userId: string; balance: Satang; currency: 'THB'; name: string; kind: AccountKind }
export type TxType = 'topup' | 'transfer_in' | 'transfer_out' | 'payment'
export type Transaction = {
  id: string
  type: TxType
  /** Signed: positive for money in, negative for money out. */
  amount: Satang
  counterparty: Account | null
  createdAt: string
}

export type MoneyCommand =
  | { kind: 'topup'; amount: Satang }
  | { kind: 'transfer'; toUserId: string; amount: Satang }
  | { kind: 'payment'; payeeId: string; amount: Satang }
export type MoneyResult = { transactionId: string; balance: Satang }

const BRIEF_CODES = [
  'invalid_request',
  'invalid_amount',
  'missing_idempotency_key',
  'unauthenticated',
  'not_found',
  'idempotency_conflict',
  'insufficient_funds',
  'self_transfer',
] as const
type BriefCode = (typeof BRIEF_CODES)[number]

/** The brief's error codes plus the client's own: server failure, no connection, unexpected body. */
export type ApiErrorCode = BriefCode | 'internal' | 'network' | 'bad_response'

const MESSAGES: Record<ApiErrorCode, string> = {
  invalid_request: 'คำขอไม่ถูกต้อง',
  invalid_amount: 'จำนวนเงินไม่ถูกต้อง',
  missing_idempotency_key: 'คำขอไม่สมบูรณ์ กรุณาลองใหม่',
  unauthenticated: 'ไม่พบบัญชีนี้ กรุณาเลือกบัญชีใหม่',
  not_found: 'ไม่พบผู้รับเงิน',
  idempotency_conflict: 'รายการนี้ถูกส่งไปแล้วด้วยข้อมูลอื่น กรุณาเริ่มใหม่',
  insufficient_funds: 'ยอดเงินไม่เพียงพอ',
  self_transfer: 'โอนเงินให้ตัวเองไม่ได้',
  internal: 'ระบบขัดข้อง กรุณาลองใหม่อีกครั้ง',
  network: 'เชื่อมต่อไม่ได้ กรุณาลองใหม่อีกครั้ง',
  bad_response: 'ได้รับข้อมูลไม่ถูกต้องจากระบบ',
}

export function errorMessage(code: ApiErrorCode): string {
  return MESSAGES[code]
}

export class ApiError extends Error {
  readonly code: ApiErrorCode
  /** HTTP status, or 0 when no response arrived. */
  readonly status: number

  constructor(code: ApiErrorCode, status: number) {
    super(MESSAGES[code])
    this.name = 'ApiError'
    this.code = code
    this.status = status
  }
}

type Json = Record<string, unknown>

function fail(): never {
  throw new ApiError('bad_response', 200)
}

function record(value: unknown): Json {
  return typeof value === 'object' && value !== null && !Array.isArray(value) ? (value as Json) : fail()
}

function str(value: unknown): string {
  return typeof value === 'string' && value !== '' ? value : fail()
}

function int(value: unknown): Satang {
  return typeof value === 'number' && Number.isSafeInteger(value) ? (value as Satang) : fail()
}

function oneOf<T extends string>(value: unknown, allowed: readonly T[]): T {
  return allowed.includes(value as T) ? (value as T) : fail()
}

function list(value: unknown): unknown[] {
  return Array.isArray(record(value).items) ? (record(value).items as unknown[]) : fail()
}

const ACCOUNT_KINDS = ['user', 'merchant', 'biller'] as const
const TX_TYPES = ['topup', 'transfer_in', 'transfer_out', 'payment'] as const

function toAccount(value: unknown): Account {
  const v = record(value)
  return { id: str(v.id), kind: oneOf(v.kind, ACCOUNT_KINDS), name: str(v.name) }
}

function toWallet(value: unknown): Wallet {
  const v = record(value)
  return {
    userId: str(v.user_id),
    balance: int(v.balance),
    currency: oneOf(v.currency, ['THB'] as const),
    name: str(v.name),
    kind: oneOf(v.kind, ACCOUNT_KINDS),
  }
}

function toTransaction(value: unknown): Transaction {
  const v = record(value)
  return {
    id: str(v.id),
    type: oneOf(v.type, TX_TYPES),
    amount: int(v.amount),
    counterparty: v.counterparty === null ? null : toAccount(v.counterparty),
    createdAt: str(v.created_at),
  }
}

function toMoneyResult(value: unknown): MoneyResult {
  const v = record(value)
  return { transactionId: str(v.transaction_id), balance: int(v.balance) }
}

function toErrorCode(status: number, body: unknown): ApiErrorCode {
  if (status >= 500) return 'internal'
  const code = typeof body === 'object' && body !== null ? (body as Json).error : undefined
  return BRIEF_CODES.includes(code as BriefCode) ? (code as BriefCode) : 'internal'
}

function commandRequest(command: MoneyCommand): { path: string; body: Json } {
  switch (command.kind) {
    case 'topup':
      return { path: '/topups', body: { amount: command.amount } }
    case 'transfer':
      return { path: '/transfers', body: { to_user_id: command.toUserId, amount: command.amount } }
    case 'payment':
      return { path: '/payments', body: { payee_id: command.payeeId, amount: command.amount } }
  }
}

export type ApiClientOptions = {
  userId: string
  fetch?: typeof fetch
  basePath?: string
}

export type ApiClient = ReturnType<typeof createApiClient>

export function createApiClient({ userId, fetch: fetchFn, basePath = '/api' }: ApiClientOptions) {
  async function request(path: string, init: { method?: string; body?: Json; idempotencyKey?: string } = {}) {
    const headers: Record<string, string> = { Accept: 'application/json', 'X-User-ID': userId }
    if (init.body !== undefined) headers['Content-Type'] = 'application/json'
    if (init.idempotencyKey !== undefined) headers['Idempotency-Key'] = init.idempotencyKey

    let response: Response
    try {
      response = await (fetchFn ?? globalThis.fetch)(basePath + path, {
        method: init.method ?? 'GET',
        headers,
        body: init.body === undefined ? undefined : JSON.stringify(init.body),
      })
    } catch {
      throw new ApiError('network', 0)
    }

    let body: unknown
    try {
      body = await response.json()
    } catch {
      body = undefined
    }
    if (!response.ok) throw new ApiError(toErrorCode(response.status, body), response.status)
    return body
  }

  return {
    health: async (): Promise<void> => {
      await request('/healthz')
    },
    accounts: async () => list(await request('/accounts')).map(toAccount),
    wallet: async () => toWallet(await request('/wallets/me')),
    transactions: async (limit = 20) =>
      list(await request(`/transactions?limit=${limit}`)).map(toTransaction),
    execute: async (command: MoneyCommand, idempotencyKey: string) => {
      const { path, body } = commandRequest(command)
      return toMoneyResult(await request(path, { method: 'POST', body, idempotencyKey }))
    },
  }
}
