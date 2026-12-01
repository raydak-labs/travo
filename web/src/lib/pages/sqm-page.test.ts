import { render } from 'svelte/server';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import {
  getSqmQueryKey,
  listNetworkInterfacesQueryKey,
} from '../api/gen/@tanstack/svelte-query.gen';
import { resetQueries, seedQuery } from '../query.test-helper';
import SQM from './SQM.svelte';

describe('SQM page', () => {
  beforeEach(resetQueries);

  it('renders essential settings form and secondary LuCI link', () => {
    vi.stubGlobal('window', { location: { protocol: 'http:', hostname: '192.168.1.1' } });
    seedQuery(getSqmQueryKey(), {
      enabled: false,
      interface: 'eth1',
      download: 85000,
      upload: 10000,
      qdisc: 'cake',
      script: 'piece_of_cake.qos',
      linklayer: 'none',
      overhead: 0,
    });
    seedQuery(listNetworkInterfacesQueryKey(), {
      partial: false,
      interfaces: [{ name: 'wan', device: 'eth1', uplink: true }],
    });
    const body = render(SQM).body;
    vi.unstubAllGlobals();

    expect(body).toContain('SQM');
    expect(body).toContain('Queue settings');
    expect(body).toContain('Enable SQM');
    expect(body).toContain('Download speed (kbit/s)');
    expect(body).toContain('Upload speed (kbit/s)');
    expect(body).toContain('Queue discipline');
    expect(body).toContain('Queue setup script');
    expect(body).toContain('Link layer adaptation');
    expect(body).toContain('Per-packet overhead (bytes)');
    expect(body).toContain('Save settings');
    expect(body).toMatch(/href="[^"]*admin\/network\/sqm"/);
  });
});
