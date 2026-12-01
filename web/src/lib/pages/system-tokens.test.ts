import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import type { Token } from '../api/gen';
import { getApiTokensQueryKey } from '../api/gen/@tanstack/svelte-query.gen';
import { resetQueries, seedQuery, seedQueryError } from '../query.test-helper';
import SystemTokens from './SystemAccess.svelte';
import TokenSecretDialog from './TokenSecretDialog.svelte';

const token: Token = {
  id: 'a'.repeat(32),
  name: 'Home Assistant',
  scope: 'admin',
  created_at: '2026-11-18T09:30:00Z',
};

function page(tokens: Token[]) {
  seedQuery(getApiTokensQueryKey(), tokens);
  return render(SystemTokens).body;
}

describe('Access page: API tokens', () => {
  beforeEach(resetQueries);

  it('empty: says so and offers Create token (the form opens in a dialog)', () => {
    const body = page([]);
    expect(body).toContain('No API tokens yet.');
    expect(body).toContain('Create token');
  });

  it('lists tokens with scope and a labelled revoke, never a secret', () => {
    const body = page([token]);
    expect(body).toContain('Home Assistant');
    expect(body).toContain('Admin');
    expect(body).toContain('aria-label="Revoke Home Assistant"');
    expect(body).not.toContain('tgt_');
  });

  it('opens with the Access page header, without a back link (the nav reaches System)', () => {
    const body = page([]);
    expect(body).toMatch(/<h1[^>]*>Access<\/h1>/);
    expect(body).not.toContain('href="#/system"');
  });

  it('shows the load error with retry', () => {
    seedQueryError(getApiTokensQueryKey(), 'API tokens are unavailable');
    const body = render(SystemTokens).body;
    expect(body).toContain('API tokens are unavailable');
    expect(body).toContain('Retry');
  });
});

describe('new token dialog', () => {
  it('shows the secret once with the warning and a copy button', () => {
    const body = render(TokenSecretDialog, {
      props: { created: { ...token, token: 'tgt_abc' }, close: () => {} },
    }).body;
    expect(body).toContain('value="tgt_abc"');
    expect(body).toContain('This token will not be shown again.');
    expect(body).toContain('Copy');
  });

  it('renders nothing while no token was just created', () => {
    const body = render(TokenSecretDialog, { props: { created: undefined, close: () => {} } }).body;
    expect(body).not.toContain('tgt_');
    expect(body).not.toContain('will not be shown again');
  });
});
