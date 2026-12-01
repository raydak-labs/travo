import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import type { ClientList, Reservation } from '../api/clients';
import {
  listClientsQueryKey,
  listReservationsQueryKey,
} from '../api/gen/@tanstack/svelte-query.gen';
import { resetQueries, seedQuery } from '../query.test-helper';
import Clients from './Clients.svelte';

function page(list: ClientList, reserved: Reservation[] = []) {
  seedQuery(listClientsQueryKey(), list);
  seedQuery(listReservationsQueryKey(), reserved);
  return render(Clients).body;
}

describe('Clients page', () => {
  beforeEach(resetQueries);

  it('shows names, connection badges and actions per client', () => {
    const html = page(
      {
        partial: false,
        clients: [
          {
            mac: '9c:eb:e8:d3:f8:d1',
            ip: '192.168.1.2',
            connection: 'lan',
            reserved: false,
            blocked: false,
          },
          {
            mac: '22:4e:76:6c:2d:62',
            ip: '192.168.1.151',
            hostname: 'phone',
            connection: 'wifi',
            ssid: 'TravelAP',
            signal: -38,
            reserved: true,
            blocked: true,
          },
        ],
      },
      [{ mac: '22:4e:76:6c:2d:62', ip: '192.168.1.151', owned: true }],
    );
    expect(html).toContain('phone');
    expect(html).toContain('WiFi · -38 dBm');
    expect(html).toContain('on TravelAP');
    expect(html).toContain('Reserved IP');
    expect(html).toContain('Unblock');
    // Edit, wake and disconnect sit in each row's menu (rendered on open).
    expect(html).toContain('aria-label="Actions for phone"');
    expect(html).toContain('Remove the reservation for phone');
  });

  it('says when the list is partial or empty', () => {
    const html = page({ clients: [], partial: true });
    expect(html).toContain('the list may be incomplete');
    expect(html).toContain('No devices seen yet.');
  });
});
