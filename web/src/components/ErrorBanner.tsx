import type { ApiError } from '../lib/api'

type Props = { error: ApiError | string | null; onRetry?: () => void }

export function ErrorBanner({ error, onRetry }: Props) {
  if (error === null) return null
  return (
    <div role="alert" className="error-banner">
      <span>{typeof error === 'string' ? error : error.message}</span>
      {onRetry && (
        <button type="button" onClick={onRetry}>
          ลองอีกครั้ง
        </button>
      )}
    </div>
  )
}
