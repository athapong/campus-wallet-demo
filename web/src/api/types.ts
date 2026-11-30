// The app's view of the API contract (docs/brief.md, docs/design.md section 6).
// client.ts parses every response into these types; the rest of the app trusts them.

// Integer satang. Made only by the API parsers and parseBahtInput.
export type Satang = number & { readonly __brand: 'Satang' };

// One key per confirm step, reused for every retry of that submit.
export type IdempotencyKey = string & { readonly __brand: 'IdempotencyKey' };

export const accountKinds = ['user', 'merchant', 'biller'] as const;
export type AccountKind = (typeof accountKinds)[number];

export const transactionTypes = ['topup', 'transfer_in', 'transfer_out', 'payment'] as const;
export type TransactionType = (typeof transactionTypes)[number];

export type Counterparty = { id: string; kind: AccountKind; name: string };

export type Transaction = {
  id: string;
  type: TransactionType;
  amount: Satang; // signed: positive is money in, negative is money out
  counterparty: Counterparty | null; // null for a top up
  createdAt: string; // RFC 3339, UTC
};

export type TransactionPage = { items: Transaction[]; nextBefore: string | null };

export type Wallet = { userId: string; balance: Satang; currency: 'THB' };

export type Receipt = { transactionId: string; balance: Satang };

// Every non-2xx response carries {"error": code}. A request that never reached the API is "network".
export class ApiError extends Error {
  readonly code: string;
  readonly status: number | null;

  constructor(code: string, status: number | null = null) {
    super(code);
    this.name = 'ApiError';
    this.code = code;
    this.status = status;
  }
}
