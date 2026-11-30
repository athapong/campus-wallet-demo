import { QueryClient } from '@tanstack/react-query';
import { ApiError } from './api/types.ts';

// Reads retry only when the request never reached the API. An answer from the API is final.
export function createQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        retry: (failures, error) => error instanceof ApiError && error.code === 'network' && failures < 2,
        refetchOnWindowFocus: false,
      },
    },
  });
}
