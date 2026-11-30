import { useInfiniteQuery, useQuery, type QueryClient } from '@tanstack/react-query';
import { getDirectory, getTransactions, getWallet } from './client.ts';

const RECENT_LIMIT = 5;
const HISTORY_PAGE_SIZE = 50;

export function useWallet() {
  return useQuery({ queryKey: ['wallet'], queryFn: getWallet });
}

export function useRecentTransactions() {
  return useQuery({
    queryKey: ['transactions', 'recent'],
    queryFn: () => getTransactions({ limit: RECENT_LIMIT }),
  });
}

// Pages of 50 that follow next_before until the API returns null, so the user can reach the full list.
export function useHistory() {
  return useInfiniteQuery({
    queryKey: ['transactions', 'history'],
    queryFn: ({ pageParam }) => getTransactions({ limit: HISTORY_PAGE_SIZE, before: pageParam }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (lastPage) => lastPage.nextBefore ?? undefined,
    select: (data) => data.pages.flatMap((page) => page.items),
  });
}

export function useDirectory() {
  return useQuery({ queryKey: ['directory'], queryFn: getDirectory });
}

// After any money movement the balance and every transaction list are stale.
export function invalidateAfterMovement(queryClient: QueryClient): Promise<unknown> {
  return Promise.all([
    queryClient.invalidateQueries({ queryKey: ['wallet'] }),
    queryClient.invalidateQueries({ queryKey: ['transactions'] }),
  ]);
}
