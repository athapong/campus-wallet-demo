import { setupServer } from 'msw/node';
import { handlers } from '../mocks/handlers.ts';

// The mock API for every test. Override one route with server.use(...).
export const server = setupServer(...handlers);
