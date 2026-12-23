<script lang="ts">
import ArrowDown from '@lucide/svelte/icons/arrow-down';
import ArrowUp from '@lucide/svelte/icons/arrow-up';
import Bookmark from '@lucide/svelte/icons/bookmark';
import EllipsisVertical from '@lucide/svelte/icons/ellipsis-vertical';
import Trash2 from '@lucide/svelte/icons/trash-2';
import { flip } from 'svelte/animate';
import Button from '#lib/components/ui/button/button.svelte';
import * as DropdownMenu from '#lib/components/ui/dropdown-menu';
import type { WiFiProfileList, WiFiProfileSummary } from '../api/gen';
import { m } from '../paraglide/messages.js';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import EmptyState from '../ui/EmptyState.svelte';
import { motion } from '../ui/motion';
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
  <EmptyState icon={Bookmark} title={m.wifi_saved_empty()} text={m.wifi_saved_empty_text()} />
{:else}
  <ol aria-label={m.wifi_saved_title()}>
    {#each list.profiles as profile, index (profile.id)}
      {@const up = moveProfile(list.profiles, index, -1)}
      {@const down = moveProfile(list.profiles, index, 1)}
      {@const connected = profile.id === list.connected_id}
      <li animate:flip={motion()}>
        <SettingsRow
          label={`${index + 1}. ${profile.ssid}`}
          description={[securityLabel(profile.security), profile.bssid ? m.wifi_saved_pinned({ bssid: profile.bssid }) : ''].filter(Boolean).join(' · ')}
        >
          {#snippet control()}
            {#if connected}<Status kind="ok">{m.wifi_saved_in_use()}</Status>{/if}
            {#if !connected}
              <Button variant="outline" size="sm" type="button" disabled={busy || joinBusy}
                aria-label={m.wifi_join_network({ ssid: profile.ssid })}
                onclick={() => select(profile)}>{m.wifi_join_action()}</Button>
            {/if}
            <DropdownMenu.Root>
              <DropdownMenu.Trigger>
                {#snippet child({ props })}
                  <Button {...props} variant="ghost" size="icon-sm" disabled={busy} aria-label={m.table_row_menu({ name: profile.ssid })}>
                    <EllipsisVertical aria-hidden="true" size={16} />
                  </Button>
                {/snippet}
              </DropdownMenu.Trigger>
              <DropdownMenu.Content align="end">
                <DropdownMenu.Item disabled={!up} onSelect={() => up && reorder(up)}><ArrowUp aria-hidden="true" />{m.wifi_saved_move_up()}</DropdownMenu.Item>
                <DropdownMenu.Item disabled={!down} onSelect={() => down && reorder(down)}><ArrowDown aria-hidden="true" />{m.wifi_saved_move_down()}</DropdownMenu.Item>
                <DropdownMenu.Separator />
                <DropdownMenu.Item variant="destructive" onSelect={() => askForget(profile, connected)}><Trash2 aria-hidden="true" />{m.wifi_saved_forget()}</DropdownMenu.Item>
              </DropdownMenu.Content>
            </DropdownMenu.Root>
          {/snippet}
        </SettingsRow>
      </li>
    {/each}
  </ol>
{/if}

<ConfirmDialog {confirm} />
