<script lang="ts">
import Button from '#lib/components/ui/button/button.svelte';
import Switch from '#lib/components/ui/switch/switch.svelte';
import '../api/client';
import { applyTailscaleFirewall, type TailscaleSettings, type TailscaleStatus } from '../api/gen';
import { firewallRefusal } from '../api/tailscale';
import { attachGuardedTxn, createGuardedTxn } from '../guarded-txn.svelte';
import { m } from '../paraglide/messages.js';
import Notice from '../ui/Notice.svelte';
import Section from '../ui/Section.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';

let {
  status,
  disabled,
  onchange,
  refresh,
}: {
  status: TailscaleStatus;
  disabled: boolean;
  onchange: (settings: TailscaleSettings) => void;
  refresh: () => unknown;
} = $props();

const firewall = createGuardedTxn(() => refresh(), {
  submit: (_input, signal) => applyTailscaleFirewall({ signal }),
  refusal: firewallRefusal,
  confirmed: m.tailscale_fw_confirmed,
  rolledBack: m.tailscale_fw_rolled_back,
  rollbackFailed: m.tailscale_fw_rollback_failed,
});
attachGuardedTxn('tailscale-firewall', firewall, m.tailscale_applying);

const settings = $derived(status.settings);

/** Every change sends the complete settings value (strict PUT). */
function save(patch: Partial<TailscaleSettings>) {
  onchange({ ...settings, ...patch });
}
</script>

<Section title={m.tailscale_options_title()}>
  <div>
    <SettingsRow label={m.tailscale_advertise_lan()} description={m.tailscale_advertise_lan_help()} for="tailscale-advertise-lan">
      {#snippet control()}
        <Switch id="tailscale-advertise-lan" {disabled} bind:checked={() => settings.advertise_lan, (on) => void save({ advertise_lan: on })} />
      {/snippet}
    </SettingsRow>
    <SettingsRow label={m.tailscale_ssh()} description={m.tailscale_ssh_help()} for="tailscale-ssh">
      {#snippet control()}
        <Switch id="tailscale-ssh" {disabled} bind:checked={() => settings.ssh, (on) => void save({ ssh: on })} />
      {/snippet}
    </SettingsRow>
  </div>
  {#if !status.firewall_in_sync}
    <Notice tone="warn" role="status" title={m.tailscale_fw_needed()}>
      {m.tailscale_fw_help()}
      {#snippet actions()}
        {#if !firewall.busy}
          <Button variant="outline" size="sm" type="button" {disabled} onclick={() => firewall.run()}>{m.tailscale_fw_apply()}</Button>
        {/if}
      {/snippet}
    </Notice>
  {/if}
</Section>
