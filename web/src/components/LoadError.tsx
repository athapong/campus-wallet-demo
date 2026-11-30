import { messageFor } from '../errors.ts';

export function LoadError({ error, onRetry }: { error: Error; onRetry: () => void }) {
  return (
    <div className="load-error">
      <p role="alert">{messageFor(error)}</p>
      <button type="button" className="button-secondary" onClick={onRetry}>
        ลองใหม่
      </button>
    </div>
  );
}
