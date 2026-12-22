import { session } from '../session.svelte';
import { withCSRF } from './csrf';
import { client } from './transport';

// A 401 from these is a wrong password, not an expired session.
const AUTH_ENDPOINTS = ['/api/v1/auth/login', '/api/v1/setup/password'];

export function isAuthEndpoint(url: string): boolean {
  const { pathname } = new URL(url, 'http://localhost');
  return AUTH_ENDPOINTS.includes(pathname);
}

/** Response hook: any other 401 means the session is gone, so the guard must show login. */
export function expireSession(response: Response, request: Request): void {
  if (response.status === 401 && !isAuthEndpoint(request.url)) session.expire();
}

client.setConfig({ onRequest: withCSRF, onResponse: expireSession });

// Lives apart so `session.svelte.ts` can use it without importing this module back.
export { scopedAPIClient } from './scoped-client';
export { client };
