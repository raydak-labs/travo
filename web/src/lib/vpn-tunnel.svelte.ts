import './api/client';
import { setVpnTunnel, type TunnelStatus, type List as VpnProfiles } from './api/gen';
import { createGuardedTxn, type GuardedTxn } from './guarded-txn.svelte';
import { m } from './paraglide/messages.js';

/** Enabled means the tunnel is configured on, whether or not it is up yet. */
export function tunnelEnabled(state: TunnelStatus['state']): boolean {
  return state !== 'disabled' && state !== 'configured';
}

/**
 * The profile a tunnel that is on was applied with, or the one selected for the next start.
 * Selecting does not restart the tunnel, so the two can differ. undefined: not known.
 */
export function tunnelProfile(
  snapshot: TunnelStatus,
  list: VpnProfiles | undefined,
): { id: string; name: string } | undefined {
  const id = tunnelEnabled(snapshot.state) ? snapshot.profile_id : list?.selected_id;
  return list?.profiles.find((p) => p.id === id);
}

/** Why a tunnel in state `disabled` cannot start: nothing saved, or nothing selected. */
export function missingProfile(list: VpnProfiles | undefined): string {
  return list?.profiles.length ? m.vpn_no_profile_selected() : m.vpn_no_profile();
}

/**
 * The two kill switch states that surprise people: off while the tunnel runs (traffic can leak)
 * and on while it does not (LAN devices have no internet).
 */
export function killSwitchEffect(
  snapshot: TunnelStatus | undefined,
  enabled: boolean | undefined,
): 'leaks' | 'blocks' | undefined {
  if (!snapshot || snapshot.stale || enabled === undefined) return undefined;
  const connected = snapshot.state === 'connected';
  if (connected === enabled) return undefined;
  return connected ? 'leaks' : 'blocks';
}

/** Maps a refused POST /vpn/tunnel to the message the VPN page and dashboard share. */
export function tunnelRefusal(code: string | undefined): { message?: string; error?: string } {
  switch (code) {
    case 'vpn_profile_required':
      return { error: m.vpn_tunnel_profile_required() };
    case 'vpn_no_change':
      return { message: m.vpn_tunnel_no_change() };
    case 'transaction_pending':
      return { error: m.vpn_tunnel_busy() };
    case 'vpn_ipv6_enabled':
      return { error: m.vpn_tunnel_ipv6_enabled() };
    case 'ipv6_foreign_config':
      return { error: m.ipv6_err_foreign() };
    default:
      return { error: m.vpn_tunnel_failed() };
  }
}

/** Splits the routes textarea into prefixes: one per line or comma, blanks dropped. */
export function parseRoutes(text: string): string[] {
  return text
    .split(/[\s,]+/)
    .map((route) => route.trim())
    .filter((route) => route !== '');
}

/** Maps a refused POST /vpn/split to its message. */
export function splitRefusal(code: string | undefined): { message?: string; error?: string } {
  switch (code) {
    case 'validation':
      return { error: m.vpn_split_invalid() };
    case 'vpn_profile_required':
      return { error: m.vpn_split_profile_required() };
    case 'vpn_no_change':
      return { message: m.vpn_split_no_change() };
    case 'transaction_pending':
      return { error: m.vpn_tunnel_busy() };
    default:
      return { error: m.vpn_split_failed() };
  }
}

/** Maps a refused POST /vpn/killswitch to its message. */
export function killSwitchRefusal(code: string | undefined): { message?: string; error?: string } {
  switch (code) {
    case 'vpn_not_connected':
      return { error: m.vpn_kill_not_connected() };
    case 'vpn_killswitch_unsupported':
      return { error: m.vpn_kill_unsupported() };
    case 'vpn_no_change':
      return { message: m.vpn_kill_no_change() };
    case 'transaction_pending':
      return { error: m.vpn_tunnel_busy() };
    default:
      return { error: m.vpn_kill_failed() };
  }
}

/**
 * Guarded WireGuard tunnel toggle: request, poll the transaction, confirm or roll back.
 * `refresh` reloads authoritative status after every settled outcome.
 */
export function createTunnelControl(refresh: () => unknown): TunnelControl {
  let enabling = false;
  return createGuardedTxn<boolean>(refresh, {
    submit: (enabled, signal) => {
      enabling = enabled;
      return setVpnTunnel({ enabled }, { signal });
    },
    checkFailed: () => (enabling ? m.vpn_tunnel_did_not_connect() : undefined),
    refusal: tunnelRefusal,
    confirmed: m.vpn_tunnel_confirmed,
    rolledBack: m.vpn_tunnel_rolled_back,
    rollbackFailed: m.vpn_tunnel_rollback_failed,
    failed: m.vpn_tunnel_failed,
    unknown: m.vpn_tunnel_unknown_result,
  });
}

export type TunnelControl = GuardedTxn<boolean>;

export const tunnelStates = {
  disabled: { kind: 'neutral', label: m.vpn_state_disabled },
  configured: { kind: 'neutral', label: m.vpn_state_disabled },
  enabled_not_up: { kind: 'warn', label: m.vpn_state_enabled_not_up },
  no_handshake: { kind: 'warn', label: m.vpn_state_no_handshake },
  connected: { kind: 'ok', label: m.vpn_state_connected },
} as const;
