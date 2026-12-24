import { render } from 'svelte/server';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { KillSwitchState, TunnelStatus } from '../api/gen';
import { getGetVpnKillSwitchQueryKey } from '../api/gen';
import { resetQueries, seedQuery } from '../query.test-helper';
import { switchState } from '../ui/switch-html.test-helper';
import { killSwitchRefusal } from '../vpn-tunnel.svelte';
import VPNKillSwitchRow from './VPNKillSwitchRow.svelte';

const tunnel = (state: TunnelStatus['state'], stale = false): TunnelStatus => ({
  state,
  stale,
  observed_at: '2026-11-13T22:47:16Z',
  handshake_age_seconds: null,
  profile_id: null,
  rx_bytes: null,
  tx_bytes: null,
  uptime_seconds: null,
});

function card(data: KillSwitchState | undefined, status?: TunnelStatus) {
  if (data) seedQuery(getGetVpnKillSwitchQueryKey(), data);
  return render(VPNKillSwitchRow, { props: { tunnel: status } }).body.replace(/<!--.*?-->/g, '');
}

const kill_ = (body: string) => switchState(body, 'vpn-kill-switch');

describe('VPN kill switch row', () => {
  beforeEach(() => {
    resetQueries();
    vi.stubGlobal('fetch', () => new Promise(() => {}));
  });

  it('warns of the leak risk only while a tunnel is up without it', () => {
    expect(card({ enabled: false, zone: false }, tunnel('connected'))).toContain('Leak risk');
    expect(card({ enabled: true, zone: true }, tunnel('connected'))).not.toContain('Leak risk');
    expect(card({ enabled: false, zone: false }, tunnel('disabled'))).not.toContain('Leak risk');
  });

  it('can be switched on only with a connected, fresh tunnel', () => {
    expect(kill_(card({ enabled: false, zone: false }, tunnel('connected')))).toEqual({
      checked: false,
      disabled: false,
    });
    for (const status of [
      tunnel('no_handshake'),
      tunnel('disabled'),
      tunnel('connected', true),
      undefined,
    ]) {
      const body = card({ enabled: false, zone: true }, status);
      expect(kill_(body)).toEqual({ checked: false, disabled: true });
      expect(body).toContain('Connect the tunnel');
    }
  });

  it('can always be switched off when on and explains the effect', () => {
    const body = card({ enabled: true, zone: true }, tunnel('disabled'));
    expect(kill_(body)).toEqual({ checked: true, disabled: false });
    expect(body).toContain('only through the tunnel');
  });

  it('maps refusals', () => {
    expect(killSwitchRefusal('vpn_not_connected').error).toBe(
      'Connect the tunnel before enabling the kill switch.',
    );
    expect(killSwitchRefusal('vpn_no_change').message).toBe(
      'The kill switch is already in that state.',
    );
    expect(killSwitchRefusal('vpn_killswitch_unavailable').error).toBe(
      'Could not change the kill switch.',
    );
  });
});
