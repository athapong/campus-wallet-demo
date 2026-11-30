import { useQueryClient } from '@tanstack/react-query';
import { useId, useRef, useState, type ReactNode } from 'react';
import { invalidateAfterMovement } from '../api/queries.ts';
import { ApiError, type IdempotencyKey, type Receipt } from '../api/types.ts';
import { errorMessage } from '../errors.ts';

type Props = {
  title: string;
  children: ReactNode; // what the user is confirming
  submit: (key: IdempotencyKey) => Promise<Receipt>;
  onDone: (receipt: Receipt) => void;
  onCancel: () => void;
};

type State = { kind: 'idle' } | { kind: 'pending' } | { kind: 'failed'; code: string } | { kind: 'done' };

// The one place a money-moving request is sent from. The key is made once when the step opens
// and reused for every retry, so a retry or a double click can never move money twice.
export function ConfirmStep({ title, children, submit, onDone, onCancel }: Props) {
  const [key] = useState(() => crypto.randomUUID() as IdempotencyKey);
  const [state, setState] = useState<State>({ kind: 'idle' });
  const inFlight = useRef(false); // blocks a second click before React re-renders the disabled button
  const queryClient = useQueryClient();
  const titleId = useId();

  async function confirm() {
    if (inFlight.current) return;
    inFlight.current = true;
    setState({ kind: 'pending' });
    try {
      const receipt = await submit(key);
      setState({ kind: 'done' });
      void invalidateAfterMovement(queryClient);
      onDone(receipt);
    } catch (error) {
      setState({ kind: 'failed', code: error instanceof ApiError ? error.code : 'internal' });
    } finally {
      inFlight.current = false;
    }
  }

  const busy = state.kind === 'pending' || state.kind === 'done';

  return (
    <section className="confirm" aria-labelledby={titleId}>
      <h2 id={titleId}>{title}</h2>
      <div className="confirm-details">{children}</div>
      {state.kind === 'failed' && (
        <p className="confirm-error" role="alert">
          {errorMessage(state.code)}
        </p>
      )}
      {state.kind === 'pending' && <p role="status">กำลังดำเนินการ…</p>}
      <div className="confirm-actions">
        <button type="button" className="button-secondary" onClick={onCancel} disabled={busy}>
          ยกเลิก
        </button>
        <button type="button" className="button-primary" onClick={() => void confirm()} disabled={busy}>
          ยืนยัน
        </button>
      </div>
    </section>
  );
}
