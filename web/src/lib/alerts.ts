import type { Alert, AlertList } from './api/gen';
import { m } from './paraglide/messages.js';
import type { Route } from './router';

/** The shell banner shows danger and info alerts; warnings stay on their pages. */
export function bannerAlerts(list: AlertList | undefined): Alert[] {
  return (list?.alerts ?? []).filter((a) => a.severity !== 'warning');
}

/** The page that owns the condition. A guard belongs to the feature its name starts with. */
export function alertRoute(alert: Alert): Route {
  switch (alert.code) {
    case 'adguard_fail_open':
      return '/services/adguard';
    case 'uplink_reconnect_exhausted':
      return '/internet';
    case 'wifi_not_set_up':
      return '/wifi';
    case 'data_budget_warning':
    case 'data_budget_exceeded':
      return '/internet/usage';
    case 'firmware_upgrade_completed':
      return '/system/firmware';
    case 'stale_guard': {
      const name = alert.subject ?? '';
      if (/^(wifi-reconnect|uplink)/.test(name)) return '/internet';
      if (/^(wifi|wireless)/.test(name)) return '/wifi';
      if (/^(vpn|wireguard)/.test(name)) return '/vpn';
      if (/^tailscale/.test(name)) return '/vpn/tailscale';
      if (/^adguard/.test(name)) return '/services/adguard';
      if (/^catalog/.test(name)) return '/services';
      if (/^client-kick/.test(name)) return '/clients';
      if (/^(failover|usbtether)/.test(name)) return '/internet';
      if (/^ddns/.test(name)) return '/network/port-forwards';
      if (/^(captive|dns-layer)/.test(name)) return '/';
      if (/^interface/.test(name)) return '/network/diagnostics';
      if (/^(firmware|update)/.test(name)) return '/system/firmware';
      if (/^factory-reset/.test(name)) return '/system/firmware';
      // Also txn-in-progress: that guard names no feature and no page has a retry for it.
      return '/system';
    }
    default:
      return '/system';
  }
}

/** Text by stable code; the API never sends prose. */
export function alertMessage(alert: Alert): string {
  switch (alert.code) {
    case 'stale_guard':
      return m.alert_stale_guard({ name: alert.subject ?? '' });
    case 'overlay_low':
      return m.alert_overlay_low();
    case 'persistence_degraded':
      return m.alert_persistence_degraded();
    case 'adguard_fail_open':
      return m.alert_adguard_fail_open();
    case 'uplink_reconnect_exhausted':
      return m.alert_uplink_reconnect_exhausted();
    case 'data_budget_warning':
      return m.alert_data_budget_warning();
    case 'data_budget_exceeded':
      return m.alert_data_budget_exceeded();
    case 'firmware_upgrade_completed':
      return m.alert_firmware_upgrade_completed();
    case 'memory_low':
      return m.alert_memory_low();
    case 'wifi_not_set_up':
      return m.alert_wifi_not_set_up();
  }
}
