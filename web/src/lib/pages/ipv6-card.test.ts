import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import { getGetIpv6SettingsQueryKey } from '../api/gen';
import { resetQueries, seedQuery } from '../query.test-helper';
import IPv6Card from './IPv6Card.svelte';

describe('IPv6 card', () => {
  beforeEach(resetQueries);

  it.each([true, false])('carries the state (%s) in its one switch, without a chip', (enabled) => {
    seedQuery(getGetIpv6SettingsQueryKey(), { enabled });
    const { body } = render(IPv6Card);
    expect(body).toMatch(new RegExp(`role="switch"[^>]*aria-checked="${enabled}"`));
    expect(body).not.toContain('data-slot="badge"');
  });

  it('has no switch before the state is known', () => {
    expect(render(IPv6Card).body).not.toContain('role="switch"');
  });
});
