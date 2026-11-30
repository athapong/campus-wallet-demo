import {
  accountKinds,
  ApiError,
  transactionTypes,
  type Counterparty,
  type IdempotencyKey,
  type Receipt,
  type Satang,
  type Transaction,
  type TransactionPage,
  type Wallet,
} from './types.ts';

// Every call goes to relative /api, which Vite (dev) and nginx (container) proxy to the Go API.

const DEFAULT_USER = 'stu-001';
const USER_STORAGE_KEY = 'cw.user';
const ACCOUNT_ID = /^[a-z0-9-]{1,64}$/;

// The current user for this browser tab: `?as=<id>` sets it and sessionStorage keeps it across navigation.
export function currentUser(): string {
  const fromUrl = new URLSearchParams(window.location.search).get('as');
  if (fromUrl !== null && ACCOUNT_ID.test(fromUrl)) {
    sessionStorage.setItem(USER_STORAGE_KEY, fromUrl);
    return fromUrl;
  }
  return sessionStorage.getItem(USER_STORAGE_KEY) ?? DEFAULT_USER;
}

type RequestOptions = { body?: object; idempotencyKey?: IdempotencyKey };

async function request<T>(path: string, parse: (json: unknown) => T, options: RequestOptions = {}): Promise<T> {
  const headers: Record<string, string> = { 'X-User-ID': currentUser() };
  if (options.idempotencyKey) headers['Idempotency-Key'] = options.idempotencyKey;
  const init: RequestInit = { method: options.body ? 'POST' : 'GET', headers };
  if (options.body) {
    headers['Content-Type'] = 'application/json';
    init.body = JSON.stringify(options.body);
  }

  let response: Response;
  try {
    response = await fetch(new URL(`/api${path}`, window.location.origin), init);
  } catch {
    throw new ApiError('network');
  }
  const json: unknown = await response.json().catch(() => null);
  if (!response.ok) {
    const code = isRecord(json) && typeof json.error === 'string' ? json.error : 'internal';
    throw new ApiError(code, response.status);
  }
  return parse(json);
}

export function getWallet(): Promise<Wallet> {
  return request('/wallets/me', (json) => {
    const o = record(json);
    if (o.currency !== 'THB') throw malformed();
    return { userId: string(o.user_id), balance: satang(o.balance), currency: 'THB' };
  });
}

export function getTransactions(query: { limit: number; before?: string | undefined }): Promise<TransactionPage> {
  const params = new URLSearchParams({ limit: String(query.limit) });
  if (query.before !== undefined) params.set('before', query.before);
  return request(`/transactions?${params.toString()}`, (json) => {
    const o = record(json);
    return {
      items: array(o.items).map(parseTransaction),
      nextBefore: o.next_before === null || o.next_before === undefined ? null : string(o.next_before),
    };
  });
}

export function getDirectory(): Promise<Counterparty[]> {
  return request('/directory', (json) => array(record(json).items).map(parseCounterparty));
}

export function postTopup(key: IdempotencyKey, body: { amount: Satang }): Promise<Receipt> {
  return request('/topups', parseReceipt, { idempotencyKey: key, body: { amount: body.amount } });
}

export function postTransfer(key: IdempotencyKey, body: { toUserId: string; amount: Satang }): Promise<Receipt> {
  return request('/transfers', parseReceipt, {
    idempotencyKey: key,
    body: { to_user_id: body.toUserId, amount: body.amount },
  });
}

export function postPayment(key: IdempotencyKey, body: { payeeId: string; amount: Satang }): Promise<Receipt> {
  return request('/payments', parseReceipt, {
    idempotencyKey: key,
    body: { payee_id: body.payeeId, amount: body.amount },
  });
}

// Parsers for the wire format. A response that does not match the contract is an "internal" error.

function parseTransaction(json: unknown): Transaction {
  const o = record(json);
  return {
    id: string(o.id),
    type: oneOf(o.type, transactionTypes),
    amount: satang(o.amount),
    counterparty: o.counterparty === null ? null : parseCounterparty(o.counterparty),
    createdAt: string(o.created_at),
  };
}

function parseCounterparty(json: unknown): Counterparty {
  const o = record(json);
  return { id: string(o.id), kind: oneOf(o.kind, accountKinds), name: string(o.name) };
}

function parseReceipt(json: unknown): Receipt {
  const o = record(json);
  return { transactionId: string(o.transaction_id), balance: satang(o.balance) };
}

const malformed = () => new ApiError('internal');

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === 'object' && v !== null && !Array.isArray(v);
}

function record(v: unknown): Record<string, unknown> {
  if (!isRecord(v)) throw malformed();
  return v;
}

function array(v: unknown): unknown[] {
  if (!Array.isArray(v)) throw malformed();
  return v;
}

function string(v: unknown): string {
  if (typeof v !== 'string') throw malformed();
  return v;
}

function satang(v: unknown): Satang {
  if (!Number.isSafeInteger(v)) throw malformed();
  return v as Satang;
}

function oneOf<T extends string>(v: unknown, values: readonly T[]): T {
  if (!values.includes(v as T)) throw malformed();
  return v as T;
}
