import { render } from 'svelte/server';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { getSystemInfoQueryKey } from '../api/gen/@tanstack/svelte-query.gen';
import { resetQueries, seedQuery } from '../query.test-helper';

const info = {
  hostname: 'OpenWrt',
  model: 'GL.iNet GL-AXT1800',
  board_name: 'glinet,gl-axt1800',
  openwrt: '25.12.6',
  revision: 'r33311-981c978eff',
  target: 'qualcommax/ipq60xx',
  kernel: '6.12.112',
  uptime_seconds: 224,
  load: [0.39, 0.24, 0.1] as [number, number, number],
  memory: { total_bytes: 428646400, available_bytes: 149295104 },
  storage: { total_bytes: 81616896, available_bytes: 69513216 },
  app: { version: 'dev', build_time: '' },
};

describe('System overview', () => {
  beforeEach(resetQueries);

  it('renders the fixture values once the query is loaded', async () => {
    vi.doMock('../theme.svelte', () => ({ theme: { value: 'light', toggle: () => {} } }));
    // The settings and SSH key cards have their own tests.
    vi.doMock('./SystemSettingsCard.svelte', () => ({ default: () => {} }));
    vi.doMock('./SystemSSHKeysCard.svelte', () => ({ default: () => {} }));
    const { default: System } = await import('./System.svelte');
    // A server render never runs effects, so seed the query the page reads.
    seedQuery(getSystemInfoQueryKey(), info);
    const { body } = render(System);
    vi.unstubAllGlobals();
    vi.doUnmock('./SystemSettingsCard.svelte');
    vi.doUnmock('./SystemSSHKeysCard.svelte');
    for (const text of [
      'System',
      'Download backup',
      'GL.iNet GL-AXT1800',
      'OpenWrt',
      '25.12.6',
      'r33311-981c978eff',
      '6.12.112',
      '3m',
      '0.39 · 0.24 · 0.10',
      '266.4 MB of 408.8 MB',
      '11.5 MB of 77.8 MB',
      'dev',
      '—',
    ]) {
      expect(body).toContain(text);
    }
  });
});
