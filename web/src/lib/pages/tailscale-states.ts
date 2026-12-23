import type { TailscaleStatus } from '../api/gen';
import { type TailscalePhase, tailscaleActivity, tailscalePhase } from '../api/tailscale';
import { m } from '../paraglide/messages.js';
import type { StatusKind } from '../ui/status';

/** One label and tone per Tailscale phase, shared by the VPN overview and the Tailscale page. */
export const tailscaleStates: Record<TailscalePhase, { kind: StatusKind; label: () => string }> = {
  absent: { kind: 'neutral', label: m.tailscale_state_absent },
  stopped: { kind: 'neutral', label: m.tailscale_state_off },
  login: { kind: 'warn', label: m.tailscale_state_login },
  connected: { kind: 'ok', label: m.tailscale_state_connected },
  off: { kind: 'neutral', label: m.tailscale_state_off },
  starting: { kind: 'info', label: m.tailscale_state_starting },
};

/** The state chip of the Tailscale page: a running or unfinished change comes before the phase. */
export function tailscaleChip(st: TailscaleStatus): { kind: StatusKind; label: string } {
  switch (tailscaleActivity(st)) {
    case 'running':
      return { kind: 'info', label: m.tailscale_busy() };
    case 'install-unfinished':
    case 'change-unfinished':
      return { kind: 'warn', label: m.tailscale_unfinished() };
    default: {
      const { kind, label } = tailscaleStates[tailscalePhase(st)];
      return { kind, label: label() };
    }
  }
}

/** The one-line state beside the switch on the dashboard and the VPN page. */
export function tailscaleHint(st: TailscaleStatus): string {
  const state = tailscaleStates[tailscalePhase(st)].label();
  return st.blocked ? `${state} · ${m.tailscale_unfinished()}` : state;
}
