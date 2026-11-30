import { ApiError } from './api/types.ts';

// Thai message for each API error code (docs/brief.md error table), plus the client's own codes.
const messages = {
  invalid_request: 'คำขอไม่ถูกต้อง กรุณาลองใหม่',
  invalid_amount: 'จำนวนเงินไม่ถูกต้อง',
  missing_idempotency_key: 'คำขอไม่ครบถ้วน กรุณาลองใหม่',
  unauthenticated: 'ไม่พบผู้ใช้งาน',
  not_found: 'ไม่พบผู้รับเงิน',
  idempotency_conflict: 'รายการนี้ถูกส่งไปแล้วด้วยข้อมูลอื่น',
  insufficient_funds: 'ยอดเงินไม่เพียงพอ',
  self_transfer: 'ไม่สามารถโอนเงินให้ตัวเองได้',
  network: 'เชื่อมต่อไม่ได้ กรุณาลองใหม่',
} as const satisfies Record<string, string>;

const fallback = 'เกิดข้อผิดพลาด กรุณาลองใหม่';

export function errorMessage(code: string): string {
  return Object.hasOwn(messages, code) ? messages[code as keyof typeof messages] : fallback;
}

// The Thai message for anything a request can throw.
export function messageFor(error: unknown): string {
  return errorMessage(error instanceof ApiError ? error.code : 'internal');
}
