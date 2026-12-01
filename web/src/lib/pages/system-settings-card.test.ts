import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import { getSystemSettingsQueryKey } from '../api/gen/@tanstack/svelte-query.gen';
import { resetQueries, seedQuery, seedQueryError } from '../query.test-helper';
import SystemSettingsCard from './SystemSettingsCard.svelte';

describe('Device settings card', () => {
  beforeEach(resetQueries);
  it('offers the zone list and the NTP fields', () => {
    seedQuery(getSystemSettingsQueryKey(), {
      settings: {
        hostname: 'OpenWrt',
        zonename: 'UTC',
        timezone: 'GMT0',
        ntp: { enabled: true, servers: ['0.openwrt.pool.ntp.org'] },
      },
      zonenames: ['UTC', 'Europe/Berlin'],
    });
    const body = render(SystemSettingsCard).body;
    expect(body).toContain('Device settings');
    expect(body).toContain('list="travo-zonenames"');
    expect(body).toContain('<option value="Europe/Berlin">');
    expect(body).toContain('Time servers');
    expect(body).toContain('Save settings');
  });

  it('shows a load error with retry instead of the form', () => {
    seedQueryError(getSystemSettingsQueryKey(), 'Device settings are unavailable');
    const body = render(SystemSettingsCard).body;
    expect(body).toContain('Device settings are unavailable');
    // The form is gone; its Save in the card footer stays but cannot submit.
    expect(body).not.toContain('Time servers');
    expect(body.replace(/<!--.*?-->/g, '')).toMatch(/<button[^>]*disabled[^>]*>Save settings/);
  });
});
