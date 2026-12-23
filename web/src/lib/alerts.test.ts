import { describe, expect, it } from 'vitest';
import { alertMessage, alertRoute, bannerAlerts } from './alerts';
import type { Alert } from './api/gen';

const alert = (over: Partial<Alert>): Alert => ({
  id: 'x',
  code: 'overlay_low',
  severity: 'warning',
  since: null,
  ...over,
});

describe('alerts', () => {
  it('banners danger and info alerts, never warnings', () => {
    const list = {
      alerts: [
        alert({ id: 'a', code: 'adguard_fail_open', severity: 'danger' }),
        alert({ id: 'b', code: 'overlay_low' }),
        alert({ id: 'c', code: 'firmware_upgrade_completed', severity: 'info' }),
      ],
    };
    expect(bannerAlerts(list).map((a) => a.id)).toEqual(['a', 'c']);
    expect(alertRoute(alert({ code: 'firmware_upgrade_completed' }))).toBe('/system/firmware');
    expect(alertMessage(alert({ code: 'firmware_upgrade_completed' }))).toContain(
      'upgrade finished',
    );
    expect(alertRoute(alert({ code: 'memory_low', severity: 'danger' }))).toBe('/system');
    expect(alertMessage(alert({ code: 'memory_low' }))).toContain('low on memory');
    expect(bannerAlerts(undefined)).toEqual([]);
  });

  it('links each alert to its owning page', () => {
    expect(alertRoute(alert({ code: 'adguard_fail_open' }))).toBe('/services/adguard');
    expect(alertRoute(alert({ code: 'uplink_reconnect_exhausted' }))).toBe('/internet');
    expect(alertRoute(alert({ code: 'stale_guard', subject: 'wifi-reconnect-in-progress' }))).toBe(
      '/internet',
    );
    expect(alertRoute(alert({ code: 'wifi_not_set_up' }))).toBe('/wifi');
    expect(alertRoute(alert({ code: 'persistence_degraded' }))).toBe('/system');
    expect(alertRoute(alert({ code: 'data_budget_exceeded' }))).toBe('/internet/usage');
    expect(alertMessage(alert({ code: 'data_budget_warning' }))).toContain('almost used up');
    const guard = (subject: string) => alertRoute(alert({ code: 'stale_guard', subject }));
    expect(guard('wifi-apply-in-progress')).toBe('/wifi');
    expect(guard('vpn-tunnel-in-progress')).toBe('/vpn');
    expect(guard('tailscale-change-in-progress')).toBe('/vpn/tailscale');
    expect(guard('adguard-install-in-progress')).toBe('/services/adguard');
    expect(guard('adguard-topology-in-progress')).toBe('/services/adguard');
    expect(guard('catalog-package-in-progress')).toBe('/services');
    expect(guard('client-kick-in-progress')).toBe('/clients');
    expect(guard('firmware-upgrade-in-progress')).toBe('/system/firmware');
    expect(guard('update-in-progress')).toBe('/system/firmware');
    expect(guard('factory-reset-in-progress')).toBe('/system/firmware');
    expect(guard('failover-install-in-progress')).toBe('/internet');
    expect(guard('usbtether-install-in-progress')).toBe('/internet');
    expect(guard('ddns-install-in-progress')).toBe('/network/port-forwards');
    expect(guard('interface-restart-in-progress')).toBe('/network/diagnostics');
    expect(guard('captive-dhcp-renew-in-progress')).toBe('/');
    expect(guard('dns-layer-in-progress')).toBe('/');
    expect(guard('reboot-in-progress')).toBe('/system');
    expect(guard('txn-in-progress')).toBe('/system');
  });

  it('names the guard in its message', () => {
    expect(
      alertMessage(alert({ code: 'stale_guard', subject: 'wifi-apply-in-progress' })),
    ).toContain('wifi-apply-in-progress');
  });
});
