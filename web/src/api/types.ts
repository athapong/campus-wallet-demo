export type Satang = number & { readonly __brand: 'Satang' };

export type IdempotencyKey = string & { readonly __brand: 'IdempotencyKey' };

export const accountKinds = ['user', 'merchant', 'biller'] as const;
export type AccountKind = (typeof accountKinds)[number];

export const transactionTypes = ['topup', 'transfer_in', 'transfer_out', 'payment'] as const;
export type TransactionType = (typeof transactionTypes)[number];

export type Counterparty = { id: string; kind: AccountKind; name: string };

export type Transaction = { id: string; amount: Satang; createdAt: string } & (
  { type: 'topup'; counterparty: null } | { type: Exclude<TransactionType, 'topup'>; counterparty: Counterparty }
);

export type TransactionPage = { items: Transaction[]; nextBefore: string | null };

export type Wallet = { userId: string; balance: Satang; currency: 'THB' };

export type Receipt = { transactionId: string; balance: Satang };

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
