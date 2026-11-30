import { useId } from 'react';
import { useHistory } from '../api/queries.ts';
import { LoadError } from '../components/LoadError.tsx';
import { TransactionList } from '../components/TransactionList.tsx';

export function History() {
  const history = useHistory();
  const headingId = useId();

  return (
    <section className="panel">
      <h1 id={headingId}>รายการ</h1>
      {history.isPending && <p className="empty">กำลังโหลด…</p>}
      {history.isError && <LoadError error={history.error} onRetry={() => void history.refetch()} />}
      {history.isSuccess && (
        <TransactionList items={history.data.pages.flatMap((page) => page.items)} labelledBy={headingId} />
      )}
      {history.hasNextPage && (
        <button
          type="button"
          className="button-secondary load-more"
          onClick={() => void history.fetchNextPage()}
          disabled={history.isFetchingNextPage}
        >
          ดูเพิ่มเติม
        </button>
      )}
    </section>
  );
}
