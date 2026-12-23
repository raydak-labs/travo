<script lang="ts">
import Globe from '@lucide/svelte/icons/globe';
import Button from '#lib/components/ui/button/button.svelte';
import type { TailscaleSettings, TailscaleStatus } from '../api/gen';
import { m } from '../paraglide/messages.js';
import type { createConfirm } from '../ui/confirm.svelte';
import EmptyState from '../ui/EmptyState.svelte';
import Section from '../ui/Section.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';
import Status from '../ui/Status.svelte';

let {
  status,
  disabled,
  confirm,
  onchange,
}: {
  status: TailscaleStatus;
  disabled: boolean;
  confirm: ReturnType<typeof createConfirm>;
  onchange: (settings: TailscaleSettings) => void;
} = $props();

const settings = $derived(status.settings);
const exitNodes = $derived(status.exit_nodes ?? []);

/** Every change sends the complete settings value (strict PUT). */
function save(patch: Partial<TailscaleSettings>) {
  onchange({ ...settings, ...patch });
}

// An exit node moves the default route of the router and every LAN client.
async function useExitNode(id: string, name: string) {
  const ok = await confirm.ask({
    title: m.tailscale_exit_use_title({ name }),
    description: m.tailscale_exit_use_body(),
    action: m.tailscale_exit_use(),
  });
  if (ok) save({ exit_node: id });
}
</script>

<Section title={m.tailscale_exit_title()} description={m.tailscale_exit_help()}>
  {#if exitNodes.length === 0}
    <EmptyState icon={Globe} title={m.tailscale_exit_none()} />
  {:else}
    <div>
      {#each exitNodes as node (node.id)}
        <SettingsRow label={node.host_name}>
          {#snippet control()}
          <Status kind={node.online ? 'ok' : 'neutral'}>{node.online ? m.tailscale_online() : m.tailscale_offline()}</Status>
          {#if node.id === settings.exit_node}
            <Button variant="outline" size="sm" type="button" {disabled} onclick={() => save({ exit_node: '' })}>{m.tailscale_exit_stop()}</Button>
          {:else}
            <Button variant="outline" size="sm" type="button" disabled={disabled || !node.online} onclick={() => useExitNode(node.id, node.host_name)}>{m.tailscale_exit_use()}</Button>
          {/if}
          {/snippet}
        </SettingsRow>
      {/each}
    </div>
  {/if}
</Section>
