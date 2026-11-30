import { setupServer } from 'msw/node';
import { handlers } from '../mocks/handlers.ts';

export const server = setupServer(...handlers);

export function recordRequests(pathname?: string): Request[] {
  const seen: Request[] = [];
  server.events.on('request:start', ({ request }) => {
    if (pathname === undefined || new URL(request.url).pathname === pathname) seen.push(request);
  });
  return seen;
}
