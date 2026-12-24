import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import type { ClientList, Reservation } from '../api/clients';
import { getListClientsQueryKey, getListReservationsQueryKey } from '../api/gen';
import { resetQueries, seedQuery, seedQueryError } from '../query.test-helper';
import Clients from './Clients.svelte';

function page(list: ClientList, reserved: Reservation[] = []) {
  seedQuery(getListClientsQueryKey(), list);
  seedQuery(getListReservationsQueryKey(), reserved);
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
            caller: false,
          },
          {
            mac: '22:4e:76:6c:2d:62',
            ip: '192.168.1.151',
            hostname: 'phone',
            connection: 'wifi',
            ssid: 'TravelAP',
            signal: -38,
            band: '2g',
            down_bytes: 1588666,
            up_bytes: 337230,
            reserved: true,
            blocked: true,
            caller: true,
          },
        ],
      },
      [{ mac: '22:4e:76:6c:2d:62', ip: '192.168.1.151', owned: true }],
    );
    expect(html).toContain('phone');
    expect(html).toContain('WiFi · 2.4 GHz · -38 dBm');
    expect(html).toContain('Total ↓ 1.5 MB · ↑ 329.3 KB');
    expect(html).toContain('2 online · 1 WiFi · 1 LAN');
    expect(html.match(/This device/g)).toHaveLength(1);
    expect(html).toContain('on TravelAP');
    expect(html).toContain('Reserved IP');
    expect(html).toContain('Unblock');
    // Edit, wake and disconnect sit in each row's menu (rendered on open).
    expect(html).toContain('aria-label="Actions for phone"');
    expect(html, 'a listed device needs no second list').not.toContain('Reserved, not seen');
  });

  it('lists a reservation apart only while its device is not in the list', () => {
    const html = page({ clients: [], partial: false }, [
      { mac: '22:4e:76:6c:2d:62', name: 'nas', ip: '192.168.1.20', owned: true },
    ]);
    expect(html).toContain('Reserved, not seen');
    expect(html).toContain('Remove the reservation for nas');
  });

  it('keeps the reservations when the device list fails', () => {
    seedQueryError(getListClientsQueryKey(), 'boom');
    seedQuery(getListReservationsQueryKey(), [
      { mac: '22:4e:76:6c:2d:62', name: 'nas', ip: '192.168.1.20', owned: true },
    ]);
    const html = render(Clients).body;
    expect(html).toContain('Reserved addresses');
    expect(html).toContain('Remove the reservation for nas');
  });

  it('names a device by its reservation when it has no other name', () => {
    const mac = '9c:eb:e8:d3:f8:d1';
    const html = page(
      {
        clients: [{ mac, connection: 'lan', reserved: true, blocked: false, caller: false }],
        partial: false,
      },
      [{ mac, name: 'travel-laptop', ip: '192.168.1.2', owned: true }],
    );
    expect(html).toContain('aria-label="Actions for travel-laptop"');
    expect(html).not.toContain('Unknown device');
  });

  it('says when the list is partial or empty', () => {
    const html = page({ clients: [], partial: true });
    expect(html).toContain('the list may be incomplete');
    expect(html).toContain('No devices seen yet.');
  });
});
