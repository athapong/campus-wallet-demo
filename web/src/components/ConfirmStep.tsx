import { useQueryClient } from '@tanstack/react-query';
import { useId, useState, type ReactNode } from 'react';
import { invalidateAfterMovement } from '../api/queries.ts';
import type { IdempotencyKey, Receipt } from '../api/types.ts';
import { messageFor } from '../errors.ts';

type Props = {
  title: string;
  children: ReactNode;
  submit: (key: IdempotencyKey) => Promise<Receipt>;
  onDone: (receipt: Receipt) => void;
  onCancel: () => void;
};

type State = { kind: 'idle' } | { kind: 'pending' } | { kind: 'failed'; message: string } | { kind: 'done' };

export function ConfirmStep({ title, children, submit, onDone, onCancel }: Props) {
  const [key] = useState(() => crypto.randomUUID() as IdempotencyKey);
  const [send] = useState(() => submit);
  const [state, setState] = useState<State>({ kind: 'idle' });
  const queryClient = useQueryClient();
  const titleId = useId();

  async function confirm() {
    setState({ kind: 'pending' });
    try {
      const receipt = await send(key);
      setState({ kind: 'done' });
      void invalidateAfterMovement(queryClient);
      onDone(receipt);
    } catch (error) {
      setState({ kind: 'failed', message: messageFor(error) });
    }
  }

  const busy = state.kind === 'pending' || state.kind === 'done';

  return (
    <section className="confirm" aria-labelledby={titleId}>
      <h2 id={titleId}>{title}</h2>
      <div className="confirm-details">{children}</div>
      {state.kind === 'failed' && (
        <p className="confirm-error" role="alert">
          {state.message}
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
