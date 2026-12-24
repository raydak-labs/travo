import { render } from 'svelte/server';
import { describe, expect, it } from 'vitest';
import type { Network, TxnBody } from './api/gen';
import WiFiJoinDialog from './pages/WiFiJoinDialog.svelte';
import WiFiScanList from './pages/WiFiScanList.svelte';
import { joinError, joinPhase, reduceJoin } from './wifi-join';

const network: Network = {
  ssid: 'Uplink',
  security: 'wpa2',
  access_points: [],
  bands: ['5g'],
  best_signal_dbm: -50,
};
const pending: TxnBody = {
  id: '1234567890abcdef',
  state: 'pending',
  started: '2026-11-13T22:47:16Z',
  configs: ['wireless'],
  summary: 'wifi: join Uplink',
  window_seconds: 60,
};

describe('WiFi join', () => {
  it('keeps the deadline while polling and uses the authoritative outcome', () => {
    const joining = reduceJoin({ state: 'idle' }, { type: 'start', ssid: network.ssid });
    expect(joining).toEqual({ state: 'joining', ssid: network.ssid });
    expect(reduceJoin({ state: 'idle' }, { type: 'start', ssid: 'AP', ap: true })).toEqual({
      state: 'joining',
      ssid: 'AP',
      ap: true,
    });
    const armed = reduceJoin(joining, { type: 'transaction', now: 1000, transaction: pending });
    expect(armed).toMatchObject({ state: 'pending', deadline: 61000 });
    expect(reduceJoin(armed, { type: 'transaction', now: 3000, transaction: pending })).toEqual(
      armed,
    );
    for (const state of ['restoring', 'confirmed', 'rolled_back', 'rollback_failed'] as const) {
      expect(
        reduceJoin(armed, { type: 'transaction', now: 3000, transaction: { ...pending, state } }),
      ).toMatchObject({ state });
    }
    expect(reduceJoin(armed, { type: 'failure', code: 'transaction_not_found' })).toEqual({
      state: 'failed',
      code: 'transaction_not_found',
    });
  });

  it('says a join was kept when the daemon confirmed it, without a prompt', () => {
    const confirmed = { ...pending, state: 'confirmed' as const };
    const joining = reduceJoin({ state: 'idle' }, { type: 'start', ssid: 'Uplink' });
    const kept = reduceJoin(joining, { type: 'transaction', now: 1000, transaction: confirmed });
    expect(joinPhase(kept, false)).toEqual({
      phase: 'done',
      tone: 'success',
      text: 'Connected to Uplink. The change is kept without asking because you are on a cable.',
    });

    const armed = reduceJoin(joining, { type: 'transaction', now: 1000, transaction: pending });
    expect(joinPhase(armed, false)).toMatchObject({ phase: 'pending' });
    const byUser = reduceJoin(armed, { type: 'transaction', now: 3000, transaction: confirmed });
    expect(joinPhase(byUser, false)).toMatchObject({ phase: 'done', text: 'Change confirmed' });
  });

  it('says whether a kept join was saved', () => {
    const joining = reduceJoin({ state: 'idle' }, { type: 'start', ssid: 'Uplink' });
    const armed = reduceJoin(joining, { type: 'transaction', now: 1000, transaction: pending });
    const settled = (from: typeof armed, saved_uplink: TxnBody['saved_uplink']) =>
      joinPhase(
        reduceJoin(from, {
          type: 'transaction',
          now: 3000,
          transaction: { ...pending, state: 'confirmed', saved_uplink },
        }),
        false,
      );
    expect(settled(armed, 'saved')).toEqual({
      phase: 'done',
      tone: 'success',
      text: 'The connection is kept. The network is in your saved uplinks.',
    });
    expect(settled(joining, 'saved')).toMatchObject({
      text: expect.stringMatching(
        /^Connected to Uplink\..* The network is in your saved uplinks\.$/,
      ),
    });
    expect(settled(armed, 'limit')).toMatchObject({
      tone: 'info',
      text: expect.stringContaining('32 saved uplinks'),
    });
    expect(settled(armed, 'failed')).toMatchObject({
      tone: 'info',
      text: expect.stringContaining('could not be saved'),
    });
  });

  it('marks a disconnect start and reads its transaction like a join', () => {
    const disconnecting = reduceJoin(
      { state: 'idle' },
      { type: 'start', ssid: 'HomeUplink', disconnect: true },
    );
    expect(disconnecting).toEqual({ state: 'joining', ssid: 'HomeUplink', disconnect: true });
    expect(
      reduceJoin(disconnecting, { type: 'transaction', now: 1000, transaction: pending }),
    ).toMatchObject({ state: 'pending', deadline: 61000 });
  });

  it('requires the key for WPA and hides the field on open networks', () => {
    const props = { network, close: () => {}, submit: () => {} };
    expect(render(WiFiJoinDialog, { props }).body).toContain('type="password"');
    expect(
      render(WiFiJoinDialog, { props: { ...props, network: { ...network, security: 'open' } } })
        .body,
    ).not.toContain('type="password"');
  });

  it('says that the network is connected and what joining it again is for', () => {
    const dialog = (changes: Partial<Network>, connected = true) =>
      render(WiFiJoinDialog, {
        props: {
          network: { ...network, ...changes },
          connected,
          close: () => {},
          submit: () => {},
        },
      }).body;
    expect(dialog({})).toContain('Join it again only to enter a new password.');
    const open = dialog({ security: 'open' });
    expect(open).toContain('The router is already connected to this network.');
    expect(open).not.toContain('new password');
    expect(dialog({}, false)).not.toContain('already connected');
  });

  it('offers Save as a separate explicit action only when saving is wired', () => {
    const props = { network, close: () => {}, submit: () => {} };
    expect(render(WiFiJoinDialog, { props }).body).not.toContain('Save');
    const body = render(WiFiJoinDialog, {
      props: { ...props, save: async () => undefined },
    }).body;
    expect(body).toContain('Save');
    expect(body).toContain('Join connects now, then asks if you want to keep the network.');
    expect(body).toContain('type="submit"');
  });

  it('disables joining unsupported networks', () => {
    const { body } = render(WiFiScanList, {
      props: {
        join: () => {},
        result: { networks: [{ ...network, security: 'other' }], hidden: [], radios: [] },
      },
    });
    expect(body).toMatch(/<button[^>]* disabled[ =>]/);
    expect(body).toContain(joinError('wifi_security_unsupported'));
  });

  it('distinguishes named errors and falls back for unexpected codes', () => {
    const codes = [
      'wifi_no_free_radio',
      'transaction_pending',
      'wifi_security_unsupported',
      'wifi_key_invalid',
      'wifi_network_not_found',
      'wifi_lockout_risk',
      'wifi_no_change',
      'wifi_unavailable',
      'wifi_radio_in_use',
      'wifi_ap_not_found',
      'wifi_ssid_invalid',
    ];
    expect(new Set(codes.map(joinError)).size).toBe(codes.length);
    expect(joinError('wifi_key_required')).toBe(joinError('wifi_key_invalid'));
    expect(joinError('unknown')).toBe(joinError('wifi_unavailable'));
    // A disconnect with no enabled uplink STA is refused with wifi_no_uplink.
    expect(joinError('wifi_no_uplink')).toBe('Join an uplink first.');
  });
});
