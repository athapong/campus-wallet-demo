import { http, HttpResponse, type DefaultBodyType } from 'msw';
import { db, fail, type MockResponse } from './db.ts';

// Mirrors the HTTP check order in docs/design.md section 6.

const json = (r: MockResponse) =>
  HttpResponse.json(r.body as DefaultBodyType, {
    status: r.status,
    headers: r.replayed ? { 'Idempotent-Replayed': 'true' } : {},
  });

const unauthenticated = () => json(fail(401, 'unauthenticated'));

function caller(request: Request): string | null {
  return db.authenticate(request.headers.get('X-User-ID'))?.id ?? null;
}

type MoneyField = 'to_user_id' | 'payee_id' | null;

function moneyHandler(path: string, op: 'topup' | 'transfer' | 'payment', field: MoneyField) {
  return http.post(path, async ({ request }) => {
    const user = caller(request);
    if (!user) return unauthenticated();
    const key = request.headers.get('Idempotency-Key');
    if (!key) return json(fail(400, 'missing_idempotency_key'));

    const body: unknown = await request.json().catch(() => null);
    if (typeof body !== 'object' || body === null) return json(fail(400, 'invalid_request'));
    const fields = body as Record<string, unknown>;
    const counterparty = field === null ? null : fields[field];
    if (field !== null && typeof counterparty !== 'string') {
      return json(fail(400, 'invalid_request'));
    }
    if (!Number.isSafeInteger(fields.amount)) {
      return json(fail(400, 'invalid_amount'));
    }
    return json(db.move(user, key, op, counterparty as string | null, fields.amount as number));
  });
}

export const handlers = [
  http.get('*/api/healthz', () => new HttpResponse(null, { status: 200 })),

  http.get('*/api/wallets/me', ({ request }) => {
    const user = caller(request);
    return user ? HttpResponse.json(db.wallet(user)) : unauthenticated();
  }),

  http.get('*/api/transactions', ({ request }) => {
    const user = caller(request);
    if (!user) return unauthenticated();
    const params = new URL(request.url).searchParams;
    const limit = Number(params.get('limit') ?? '20');
    if (!Number.isInteger(limit) || limit < 1 || limit > 100) {
      return json(fail(400, 'invalid_request'));
    }
    return json(db.page(user, limit, params.get('before')));
  }),

  http.get('*/api/directory', ({ request }) => {
    const user = caller(request);
    return user ? HttpResponse.json(db.directory(user)) : unauthenticated();
  }),

  moneyHandler('*/api/topups', 'topup', null),
  moneyHandler('*/api/transfers', 'transfer', 'to_user_id'),
  moneyHandler('*/api/payments', 'payment', 'payee_id'),
];
