import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import { getWanSettingsQueryKey } from '../api/gen/@tanstack/svelte-query.gen';
import { resetQueries, seedQuery } from '../query.test-helper';
import WANCard from './WANCard.svelte';

describe('WAN card', () => {
  beforeEach(resetQueries);

  it('shows the protocol choice and the port', () => {
    seedQuery(getWanSettingsQueryKey(), {
      proto: 'dhcp',
      ipaddr: '',
      gateway: '',
      dns: [],
      username: '',
      password_set: false,
      device: 'wan',
    });
    const body = render(WANCard).body;
    // The protocol is a select; its closed trigger shows the current choice.
    expect(body).toContain('DHCP (automatic)');
    expect(body).toContain('data-slot="select-trigger"');
    expect(body).toContain('Runs on port wan.');
    expect(body).toContain('Apply WAN settings');
  });
});
