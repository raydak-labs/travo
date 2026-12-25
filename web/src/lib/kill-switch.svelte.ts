import { getGetVpnKillSwitchQueryKey, getGetVpnStatusQueryKey } from './api/gen';
import { fetchKillSwitch, fetchVpnStatus } from './api/vpn-status';
import { apiQuery } from './query';
import { killSwitchEffect } from './vpn-tunnel.svelte';

/** What the kill switch does to the LAN right now. A failed read answers nothing: hints explain only what is known. */
export function createKillSwitchEffect() {
  const vpn = apiQuery(() => getGetVpnStatusQueryKey(), fetchVpnStatus, 10_000);
  const killSwitch = apiQuery(() => getGetVpnKillSwitchQueryKey(), fetchKillSwitch, 30_000);
  return {
    get value() {
      if (vpn.isError || killSwitch.isError) return undefined;
      return killSwitchEffect(vpn.data, killSwitch.data?.enabled);
    },
  };
}
