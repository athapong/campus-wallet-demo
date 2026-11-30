import { ApiError } from '../api/types.ts';
import { errorMessage } from '../errors.ts';

export function LoadError({ error, onRetry }: { error: Error; onRetry: () => void }) {
  return (
    <div className="load-error">
      <p role="alert">{errorMessage(error instanceof ApiError ? error.code : 'internal')}</p>
      <button type="button" className="button-secondary" onClick={onRetry}>
        ลองใหม่
      </button>
    </div>
  );
}
