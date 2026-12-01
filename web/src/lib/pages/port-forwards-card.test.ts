import { render } from 'svelte/server';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { listPortForwardsQueryKey } from '../api/gen/@tanstack/svelte-query.gen';
import { resetQueries, seedQuery } from '../query.test-helper';
import PortForwardsCard from './PortForwardsCard.svelte';

const base = { src: 'wan', dest: 'lan', target: 'DNAT', enabled: true };

describe('port forwards card', () => {
  beforeEach(() => {
    resetQueries();
    vi.stubGlobal('fetch', () => new Promise(() => {}));
  });
  it('lists forwards; only Travo forwards are removable', () => {
    seedQuery(listPortForwardsQueryKey(), [
      {
        ...base,
        id: 'travo_fwd_1',
        name: 'NAS',
        proto: 'both',
        external_port: '8080',
        target_ip: '192.168.1.50',
        target_port: '80',
        owned: true,
      },
      {
        ...base,
        id: 'cfg0ab',
        name: '',
        proto: 'tcp',
        external_port: '22001',
        target_ip: '',
        target_port: '22',
        owned: false,
        enabled: false,
      },
    ]);
    const body = render(PortForwardsCard).body;
    expect(body).toContain('aria-label="Remove forward NAS"');
    expect(body).not.toContain('aria-label="Remove forward cfg0ab"');
    const text = body.replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ');
    expect(text).toContain('both 8080 192.168.1.50:80');
    expect(text).toContain('tcp 22001 router:22');
    expect(body).toContain('LuCI');
    expect(body).toContain('Off');
  });

  it('empty: says so and offers the form', () => {
    seedQuery(listPortForwardsQueryKey(), []);
    const body = render(PortForwardsCard).body;
    expect(body).toContain('No port forwards.');
    expect(body).toContain('Add forward');
  });
});
