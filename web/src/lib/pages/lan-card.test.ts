import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import { getLanAddressQueryKey } from '../api/gen/@tanstack/svelte-query.gen';
import { resetQueries, seedQuery } from '../query.test-helper';
import LANAddressCard from './LANAddressCard.svelte';

describe('LAN address card', () => {
  beforeEach(resetQueries);
  it('shows the subnet and the change button', () => {
    seedQuery(getLanAddressQueryKey(), { address: '192.168.1.1/24', subnet: '192.168.1.0/24' });
    const body = render(LANAddressCard).body;
    expect(body).toContain('Current LAN subnet: 192.168.1.0/24.');
    expect(body).toContain('Change LAN address');
  });

  it('tells the new-address page a change waits for its confirm', () => {
    seedQuery(getLanAddressQueryKey(), {
      address: '192.168.8.1/24',
      subnet: '192.168.8.0/24',
      pending: { id: '0123456789abcdef', address: '192.168.8.1/24', remaining_seconds: 120 },
    });
    expect(render(LANAddressCard).body).toContain('The router moved to 192.168.8.1/24.');
  });
});
