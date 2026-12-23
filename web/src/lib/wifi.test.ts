import { describe, expect, it } from 'vitest';
import type { Network, Sta } from './api/gen';
import {
  bandLabel,
  bandsBadge,
  isConnectedNetwork,
  securityLabel,
  signalLabel,
  signalLevel,
  wifiNotSetUp,
  wifiScanErrorMessage,
} from './wifi';

describe('WiFi labels', () => {
  it('labels bands and dual-band badges', () => {
    expect(bandLabel('2g')).toBe('2.4 GHz');
    expect(bandLabel('5g')).toBe('5 GHz');
    expect(bandLabel('6g')).toBe('6 GHz');
    expect(bandLabel('unknown')).toBe('Unknown band');
    expect(bandsBadge(['2g', '5g'])).toBe('2.4 + 5 GHz');
    expect(bandsBadge(['5g'])).toBe('5 GHz');
  });

  it('labels signal and security', () => {
    expect(signalLabel(-55)).toBe('-55 dBm');
    expect(securityLabel('open')).toBe('Open');
    expect(securityLabel('wpa2')).toBe('WPA2');
    expect(securityLabel('wpa2_wpa3')).toBe('WPA2/WPA3');
    expect(securityLabel('wpa3')).toBe('WPA3');
    expect(securityLabel('other')).toBe('Other');
  });

  it('keeps scan failure codes distinct', () => {
    expect(
      wifiScanErrorMessage(Object.assign(new Error('fallback'), { code: 'wifi_scan_failed' })),
    ).toBe('No radio could complete the scan. Try again.');
    expect(
      wifiScanErrorMessage(Object.assign(new Error('fallback'), { code: 'wifi_unavailable' })),
    ).toBe('WiFi is unavailable. Try again.');
  });
});

const ap = (over: Partial<{ guest: boolean; enabled: boolean; security: string }> = {}) => ({
  guest: false,
  enabled: false,
  security: 'open',
  ...over,
});

describe('wifiNotSetUp', () => {
  it('is true for the factory APs: off and open', () => {
    expect(wifiNotSetUp([ap(), ap()])).toBe(true);
  });
  it('is false once one main AP is on or has a key', () => {
    expect(wifiNotSetUp([ap(), ap({ enabled: true })])).toBe(false);
    expect(wifiNotSetUp([ap({ security: 'protected' })])).toBe(false);
  });
  it('ignores guest APs and needs at least one main AP', () => {
    expect(wifiNotSetUp([ap({ guest: true })])).toBe(false);
    expect(wifiNotSetUp([])).toBe(false);
  });
});

describe('isConnectedNetwork', () => {
  const connected = (
    uplink: Sta['security'],
    scanned: Network['security'],
    ssid = 'HomeUplink',
  ) => {
    const sta: Sta = {
      section: 'wwan',
      radio: 'radio0',
      ssid: 'HomeUplink',
      security: uplink,
      ifname: 'phy0-sta0',
      uplink: true,
      associated: true,
    };
    return isConnectedNetwork({ radios: [], aps: [], stas: [sta] }, { ssid, security: scanned });
  };

  it('needs the same name and a security the uplink can use', () => {
    expect(connected('wpa2', 'wpa2')).toBe(true);
    expect(connected('open', 'open')).toBe(true);
    expect(connected('other', 'other')).toBe(true);
    expect(connected('wpa2', 'wpa2', 'Neighbor3')).toBe(false);
  });

  it('is not an access point of the same name with another security', () => {
    expect(connected('wpa2', 'open')).toBe(false);
    expect(connected('open', 'wpa2')).toBe(false);
    expect(connected('wpa2', 'wpa3')).toBe(false);
    expect(connected('wpa3', 'wpa2')).toBe(false);
  });

  it('accepts WPA2/WPA3 mixed mode on either side', () => {
    expect(connected('wpa2', 'wpa2_wpa3')).toBe(true);
    expect(connected('wpa3', 'wpa2_wpa3')).toBe(true);
    expect(connected('wpa2_wpa3', 'wpa2')).toBe(true);
    expect(connected('wpa2_wpa3', 'wpa3')).toBe(true);
  });
});

describe('signalLevel', () => {
  it('grades a signal for its icon', () => {
    expect([-30, -60, -61, -75, -76].map(signalLevel)).toEqual([
      'strong',
      'strong',
      'fair',
      'fair',
      'weak',
    ]);
  });
});
