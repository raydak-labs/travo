import { render } from 'svelte/server';
import { describe, expect, it } from 'vitest';
import type { USBTetherStatus } from '../api/gen';
import {
  boundLinkMissing,
  driverState,
  iphoneNotReady,
  usbTetherRefusal,
  withIphoneHint,
} from '../usbtether';
import type { UsbTetherControl } from '../usbtether-control.svelte';
import USBTetherDialog from './USBTetherDialog.svelte';

const drivers = (android: string, ios: string): USBTetherStatus['drivers'] => [
  { package: 'kmod-usb-net-rndis', phone: 'android', state: android as 'installed' },
  { package: 'kmod-usb-net-cdc-ncm', phone: 'android', state: android as 'installed' },
  { package: 'kmod-usb-net-ipheth', phone: 'ios', state: ios as 'installed' },
  { package: 'usbmuxd', phone: 'ios', state: ios as 'installed' },
];

const base: USBTetherStatus = {
  links: [],
  drivers: drivers('absent', 'absent'),
  configured: false,
  device: '',
  in_wan_zone: false,
  up: false,
  ipv4: '',
  install_blocked: false,
};

function card(data: Partial<USBTetherStatus>) {
  const status = { ...base, ...data };
  const usb: UsbTetherControl = {
    query: { data: status, isPending: false, isError: false } as UsbTetherControl['query'],
    data: status,
    busy: false,
    installing: undefined,
    install: async () => {},
    change: async () => true,
  };
  return render(USBTetherDialog, { props: { open: true, usb } }).body.replace(/<!--.*?-->/g, '');
}

describe('USB tethering dialog', () => {
  it('explains how to connect a phone', () => {
    const body = card({});
    expect(body).toContain('No phone connected');
    expect(body.match(/>Install</g)?.length).toBe(2);
  });

  it('offers a detected phone as uplink', () => {
    const body = card({
      drivers: drivers('installed', 'absent'),
      links: [{ name: 'usb0', kind: 'rndis', carrier: true }],
    });
    expect(body).toContain('usb0');
    expect(body).toContain('Add as uplink');
    expect(body.match(/>Install</g)?.length).toBe(1);
  });

  it('marks the phone in use instead of offering it again', () => {
    const body = card({
      links: [{ name: 'eth0', kind: 'ipheth', carrier: true }],
      configured: true,
      device: 'eth0',
      up: true,
      ipv4: '172.20.10.2/28',
      in_wan_zone: true,
    });
    expect(body).toContain('In use');
    expect(body).toContain('iPhone');
    expect(body).not.toContain('Add as uplink');
  });

  it('tells how to prepare an iPhone whose link has no carrier yet', () => {
    const body = card({
      drivers: drivers('absent', 'installed'),
      links: [{ name: 'eth1', kind: 'ipheth', carrier: false }],
    });
    expect(body).toContain('Unlock the iPhone, tap Trust');
    expect(card({ links: [{ name: 'eth1', kind: 'ipheth', carrier: true }] })).not.toContain(
      'tap Trust',
    );
  });

  it('says when an install is unfinished', () => {
    const body = card({ configured: true, device: 'usb0', install_blocked: true });
    expect(body).toContain('Driver install unfinished');
  });
});

describe('USB tethering helpers', () => {
  it('reads one driver state per phone; unknown is never absent', () => {
    expect(driverState({ ...base, drivers: drivers('installed', 'absent') }, 'android')).toBe(
      'installed',
    );
    expect(driverState({ ...base, drivers: drivers('installed', 'absent') }, 'ios')).toBe('absent');
    const mixed = drivers('installed', 'absent');
    mixed[1] = { ...mixed[1], state: 'unknown' } as USBTetherStatus['drivers'][number];
    expect(driverState({ ...base, drivers: mixed }, 'android')).toBe('unknown');
  });

  it('flags a bound link that is not detected', () => {
    expect(boundLinkMissing({ ...base, configured: true, device: 'usb0' })).toBe(true);
    expect(
      boundLinkMissing({
        ...base,
        configured: true,
        device: 'usb0',
        links: [{ name: 'usb0', kind: 'ncm', carrier: true }],
      }),
    ).toBe(false);
    expect(boundLinkMissing(base)).toBe(false);
  });

  it('adds the iPhone hint only for an iPhone link without carrier', () => {
    const st = (kind: 'ipheth' | 'rndis', carrier: boolean | null): USBTetherStatus => ({
      ...base,
      links: [{ name: 'eth1', kind, carrier }],
    });
    expect(iphoneNotReady(st('ipheth', false), 'eth1')).toBe(true);
    expect(iphoneNotReady(st('ipheth', null), 'eth1')).toBe(false);
    expect(iphoneNotReady(st('rndis', false), 'eth1')).toBe(false);
    expect(iphoneNotReady(st('ipheth', false), 'eth2')).toBe(false);
    expect(iphoneNotReady(undefined, 'eth1')).toBe(false);
    expect(withIphoneHint('Rolled back.', st('ipheth', false), 'eth1')).toBe(
      'Rolled back. Unlock the iPhone, tap Trust, and turn on Personal Hotspot (Allow Others to Join) before enabling.',
    );
    expect(withIphoneHint('Rolled back.', st('ipheth', true), 'eth1')).toBe('Rolled back.');
  });

  it('maps refusals', () => {
    expect(usbTetherRefusal('usbtether_no_device').error).toBe('No tethered phone was detected.');
    expect(usbTetherRefusal('usbtether_no_change').message).toBeDefined();
    expect(usbTetherRefusal('boom').error).toBe('The USB uplink change failed.');
  });
});
