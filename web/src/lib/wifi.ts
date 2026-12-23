import type { AccessPoint, Network, WiFiSummary } from './api/gen';
import { m } from './paraglide/messages.js';

export const macModeLabel = {
  default: m.wifi_mac_mode_default,
  random: m.wifi_mac_mode_random,
  custom: m.wifi_mac_mode_custom,
};

export function bandLabel(band: string): string {
  switch (band) {
    case '2g':
      return '2.4 GHz';
    case '5g':
      return '5 GHz';
    case '6g':
      return '6 GHz';
    default:
      return m.wifi_band_unknown();
  }
}

export function bandsBadge(bands: string[]): string {
  if (bands.length === 0) return '';
  return `${bands.map((band) => bandLabel(band).replace(' GHz', '')).join(' + ')} GHz`;
}

/** Rough strength of a received signal, for icons beside the exact dBm. */
export function signalLevel(dbm: number): 'strong' | 'fair' | 'weak' {
  if (dbm >= -60) return 'strong';
  return dbm >= -75 ? 'fair' : 'weak';
}

export function signalLabel(signal: number): string {
  return `${signal} dBm`;
}

export function accessPointKey(accessPoint: AccessPoint, index: number): string {
  return `${accessPoint.band}:${index}:${accessPoint.bssid}`;
}

export function securityLabel(security: AccessPoint['security']): string {
  switch (security) {
    case 'open':
      return m.wifi_security_open();
    case 'wpa2':
      return m.wifi_security_wpa2();
    case 'wpa2_wpa3':
      return m.wifi_security_wpa2_wpa3();
    case 'wpa3':
      return m.wifi_security_wpa3();
    default:
      return m.wifi_security_other();
  }
}

export function wifiScanErrorMessage(error: unknown): string {
  const code =
    typeof error === 'object' && error !== null && 'code' in error
      ? (error as { code?: unknown }).code
      : undefined;
  if (code === 'wifi_scan_failed') return m.wifi_scan_failed();
  if (code === 'wifi_unavailable') return m.wifi_unavailable();
  return error instanceof Error && error.message ? error.message : m.wifi_unavailable();
}

/** Mirrors the daemon's wifi.NotSetUp: every main AP still off and open, as OpenWrt ships it. */
export function wifiNotSetUp(
  aps: { guest: boolean; enabled: boolean; security: string }[],
): boolean {
  const main = aps.filter((ap) => !ap.guest);
  return main.length > 0 && main.every((ap) => !ap.enabled && ap.security === 'open');
}

const authentication: Record<Network['security'], string[]> = {
  open: ['open'],
  wpa2: ['psk'],
  wpa2_wpa3: ['psk', 'sae'],
  wpa3: ['sae'],
  other: ['other'],
};

/**
 * The enabled uplink STA is on this network now; an unreadable carrier is not a connection.
 * The name alone is no proof: any access point can broadcast it with another security.
 */
export function isConnectedNetwork(
  summary: WiFiSummary | undefined,
  network: Pick<Network, 'ssid' | 'security'>,
): boolean {
  return (
    summary?.stas.some(
      (sta) =>
        sta.uplink &&
        sta.associated &&
        sta.ssid === network.ssid &&
        authentication[sta.security].some((a) => authentication[network.security].includes(a)),
    ) ?? false
  );
}
