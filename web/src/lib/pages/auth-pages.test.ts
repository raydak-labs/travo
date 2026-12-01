import { render } from 'svelte/server';
import { describe, expect, it } from 'vitest';
import { client } from '../api/gen/client.gen';
import { m } from '../paraglide/messages.js';
import { session } from '../session.svelte';
import Login from './Login.svelte';
import Setup from './Setup.svelte';

// Server render: labels, autocomplete and the submit button exist in the first paint.
describe('auth pages', () => {
  it('Login: labelled password input, current-password, submit', () => {
    const { body } = render(Login);
    expect(body).toContain('for="login-password"');
    expect(body).toContain('autocomplete="current-password"');
    expect(body).toContain('type="submit"');
    expect(body).not.toMatch(/<(?:input|button)\b[^>]*\sdisabled(?:=|\s|>)/);
  });

  it('Setup: two new-password inputs', () => {
    const { body } = render(Setup);
    expect(body).toContain('for="setup-password"');
    expect(body).toContain('for="setup-confirm"');
    expect(body.match(/autocomplete="new-password"/g)).toHaveLength(2);
  });

  it('Access: the change-password dialog (Log out is in the header menu)', async () => {
    const { default: PasswordDialog } = await import('./PasswordDialog.svelte');
    expect(render(PasswordDialog).body).toContain('Change password');
    const { body } = render(PasswordDialog, { props: { open: true } });
    expect(body).toContain('for="password-current"');
    expect(body).toContain('autocomplete="current-password"');
    expect(body.match(/autocomplete="new-password"/g)).toHaveLength(2);
  });

  // A setup whose session the browser refused: the guard moves on to login, which says why.
  it('Login: shows the notice of a setup whose session was not kept', async () => {
    const fetchFn = async (request: Request) =>
      new URL(request.url).pathname === '/api/v1/setup/password'
        ? Response.json({ expires_in: 100, csrf_token: 't' })
        : Response.json({ error: 'x', code: 'unauthenticated' }, { status: 401 });
    client.setConfig({ baseUrl: 'http://daemon.test', fetch: fetchFn as unknown as typeof fetch });
    expect(await session.setup('password-1')).toEqual({ ok: false, code: 'session_not_kept' });
    const { body } = render(Login);
    expect(body).toContain('role="alert"');
    expect(body).toContain(m.setup_session_not_kept());
  });
});
