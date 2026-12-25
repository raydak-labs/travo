import { describe, expect, it } from 'vitest';
import type { DashboardConnectivity, DashboardUplinks } from './api/gen';
import {
  acceptError,
  acceptMessage,
  activeNetwork,
  captiveCardVisible,
  captiveError,
  formatCountdown,
} from './captive';

describe('captive helpers', () => {
  it('never points to the login page while the kill switch blocks it', () => {
    for (const outcome of ['needs_user', 'no_form', 'failed'] as const) {
      expect(acceptMessage(outcome, true).text).toContain('Turn the kill switch off');
    }
    expect(acceptMessage('online', true).kind).toBe('success');
    expect(acceptError(undefined, true)).toContain('Turn the kill switch off');
  });

  it('names the network that carries the traffic, never one that only is up', () => {
    const uplinks = (wifiGateway: string | null) =>
      ({
        uplinks: [
          { name: 'wan', ssid: null, gateway: wifiGateway ? null : '192.168.8.1' },
          { name: 'wwan', ssid: 'Hotel Guest', gateway: wifiGateway },
        ],
      }) as DashboardUplinks;
    expect(activeNetwork(uplinks('10.0.0.1'))).toBe('Hotel Guest');
    expect(activeNetwork(uplinks(null))).toBeNull();
    expect(activeNetwork(undefined)).toBeNull();
  });

  it('shows no card for a link that carries no traffic: its actions need an uplink', () => {
    const info = (active_interface: string | null) =>
      ({
        internet: 'offline',
        carrier: true,
        active_interface,
        captive: { dns_bypass: false, pending: false, dhcp_renew: 'not_applicable' },
      }) as DashboardConnectivity;
    expect(captiveCardVisible(info('phy0-sta0'))).toBe(true);
    expect(captiveCardVisible(info(null))).toBe(false);
  });

  it('formats the relative restore countdown', () => {
    expect(formatCountdown(300)).toBe('5:00');
    expect(formatCountdown(61)).toBe('1:01');
    expect(formatCountdown(0)).toBe('0:00');
    expect(formatCountdown(-3)).toBe('0:00');
  });

  it('names the cause for each stable error code', () => {
    expect(captiveError('captive_no_uplink_dns')).toBe('The uplink did not provide a DNS server.');
    expect(captiveError('dns_foreign_staged')).toContain('another tool');
    expect(captiveError('dns_change_pending')).toContain('did not finish');
    expect(captiveError(undefined)).toBe('The DNS change failed.');
  });

  it('reports each automatic login outcome as an expected answer', () => {
    expect(acceptMessage('online')).toEqual({
      kind: 'success',
      text: 'Logged in. The router is online.',
    });
    expect(acceptMessage('needs_user').kind).toBe('info');
    expect(acceptMessage('needs_user').text).toContain('room number');
    expect(acceptMessage('no_form').kind).toBe('error');
    expect(acceptMessage('failed').text).toContain('hotel DNS');
  });

  it('names the cause for each automatic login error code', () => {
    expect(acceptError('captive_accept_not_captive')).toBe('No hotel login is detected right now.');
    expect(acceptError('captive_accept_busy')).toContain('already running');
    expect(acceptError(undefined)).toContain('did not get online');
  });
});
