import { setupServer } from 'msw/node';
import { handlers } from '../mocks/handlers.ts';

// The mock API for every test. Override one route with server.use(...).
export const server = setupServer(...handlers);

// Collects every request to the mock API whose path is pathname (or every request), in order.
export function recordRequests(pathname?: string): Request[] {
  const seen: Request[] = [];
  server.events.on('request:start', ({ request }) => {
    if (pathname === undefined || new URL(request.url).pathname === pathname) seen.push(request);
  });
  return seen;
}
