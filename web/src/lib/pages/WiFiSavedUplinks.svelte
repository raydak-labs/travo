<script lang="ts">
import ArrowDown from '@lucide/svelte/icons/arrow-down';
import ArrowUp from '@lucide/svelte/icons/arrow-up';
import Bookmark from '@lucide/svelte/icons/bookmark';
import Trash2 from '@lucide/svelte/icons/trash-2';
import Button from '#lib/components/ui/button/button.svelte';
import type { WiFiProfileList, WiFiProfileSummary } from '../api/gen';
import { m } from '../paraglide/messages.js';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import EmptyState from '../ui/EmptyState.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';
import Status from '../ui/Status.svelte';
import { securityLabel } from '../wifi';
import { moveProfile } from '../wifi-profiles';

let {
  list,
  busy = false,
  joinBusy = false,
  reorder,
  forget,
  select,
}: {
  list: WiFiProfileList;
  busy?: boolean;
  joinBusy?: boolean;
  reorder: (ids: string[]) => void;
  forget: (profile: WiFiProfileSummary) => void;
  select: (profile: WiFiProfileSummary) => void;
} = $props();

const confirm = createConfirm();

async function askForget(profile: WiFiProfileSummary, connected: boolean) {
  const ok = await confirm.ask({
    title: m.wifi_saved_forget_confirm({ ssid: profile.ssid }),
    description: connected ? m.wifi_saved_forget_connected() : m.wifi_saved_forget_body(),
    action: m.wifi_saved_forget(),
    tone: 'danger',
  });
  if (ok) forget(profile);
}
</script>

{#if list.profiles.length === 0}
  <EmptyState icon={Bookmark} title={m.wifi_saved_empty()} />
{:else}
  <ol aria-label={m.wifi_saved_title()}>
    {#each list.profiles as profile, index (profile.id)}
      {@const up = moveProfile(list.profiles, index, -1)}
      {@const down = moveProfile(list.profiles, index, 1)}
      {@const connected = profile.id === list.connected_id}
      <li>
        <SettingsRow
          label={`${index + 1}. ${profile.ssid}`}
          description={[securityLabel(profile.security), profile.bssid ? m.wifi_saved_pinned({ bssid: profile.bssid }) : ''].filter(Boolean).join(' · ')}
        >
          {#snippet control()}
            {#if connected}<Status kind="ok">{m.wifi_connected()}</Status>{/if}
            <Button variant="outline" size="sm" type="button" disabled={busy || joinBusy}
              aria-label={m.wifi_saved_select_ssid({ ssid: profile.ssid })}
              onclick={() => select(profile)}>{m.wifi_saved_select()}</Button>
            <Button variant="ghost" size="icon" type="button" disabled={busy || !up}
              aria-label={m.wifi_saved_move_up({ ssid: profile.ssid })}
              onclick={() => up && reorder(up)}><ArrowUp aria-hidden="true" size={16} /></Button>
            <Button variant="ghost" size="icon" type="button" disabled={busy || !down}
              aria-label={m.wifi_saved_move_down({ ssid: profile.ssid })}
              onclick={() => down && reorder(down)}><ArrowDown aria-hidden="true" size={16} /></Button>
            <Button variant="ghost" size="icon" type="button" disabled={busy}
              aria-label={m.wifi_saved_forget_ssid({ ssid: profile.ssid })}
              onclick={() => askForget(profile, connected)}><Trash2 aria-hidden="true" size={16} /></Button>
          {/snippet}
        </SettingsRow>
      </li>
    {/each}
  </ol>
{/if}

<ConfirmDialog {confirm} />
