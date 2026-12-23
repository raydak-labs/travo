import { render } from 'svelte/server';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import {
  getGetAdGuardQueryKey,
  getGetServicesCatalogQueryKey,
  getGetSqmQueryKey,
} from '../api/gen';
import { resetQueries, seedQuery } from '../query.test-helper';
import Services from './Services.svelte';

const entry = (id: string, installed: boolean) => ({
  id,
  installed,
  built_in: false,
  autostart_supported: true,
  autostart: installed,
  running_supported: false,
  running: false,
  size_bytes: 1048576,
  packages: [id],
  luci_path: installed ? `admin/${id}` : '',
  version: installed ? '1.0' : '',
});

function page() {
  vi.stubGlobal('window', { location: { protocol: 'http:', hostname: '192.168.1.1' } });
  seedQuery(getGetAdGuardQueryKey(), {
    installed: true,
    running: true,
    default_dns: true,
    topology: 'default',
  });
  seedQuery(getGetServicesCatalogQueryKey(), {
    busy: false,
    entries: [entry('sqm', true), entry('watchcat', true), entry('vnstat', false)],
  });
  const body = render(Services).body;
  vi.unstubAllGlobals();
  return body;
}

describe('Services overview', () => {
  beforeEach(resetQueries);

  it('shows installed services before available ones', () => {
    const body = page();
    const installed = body.indexOf('Installed');
    const available = body.indexOf('Available');
    expect(installed).toBeGreaterThan(-1);
    expect(installed).toBeLessThan(body.indexOf('SQM'));
    expect(body.indexOf('SQM')).toBeLessThan(available);
    expect(available).toBeLessThan(body.indexOf('Install (1 MB)'));
  });

  it('shows whether SQM shapes traffic, not whether it starts at boot', () => {
    seedQuery(getGetSqmQueryKey(), { enabled: false });
    const row = page().split('SQM')[1] ?? '';
    expect(row).toContain('Off');
    expect(row).not.toContain('Starts at boot');
  });

  it('opens AdGuard Home and SQM here and other installed services in LuCI', () => {
    const body = page();
    expect(body).toContain('href="#/services/adguard"');
    expect(body).toContain('href="#/services/sqm"');
    expect(body).toContain('Configure');
    expect(body).toMatch(/href="[^"]*admin\/watchcat"/);
  });
});
