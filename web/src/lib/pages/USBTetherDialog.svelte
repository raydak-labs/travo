<script lang="ts">
import Smartphone from '@lucide/svelte/icons/smartphone';
import Button from '#lib/components/ui/button/button.svelte';
import * as Dialog from '#lib/components/ui/dialog';
import { m } from '../paraglide/messages.js';
import { loadView } from '../query';
import EmptyState from '../ui/EmptyState.svelte';
import GroupHeading from '../ui/GroupHeading.svelte';
import LoadState from '../ui/LoadState.svelte';
import SettingsRow from '../ui/SettingsRow.svelte';
import Status from '../ui/Status.svelte';
import { driverState, phoneLabel } from '../usbtether';
import type { UsbTetherControl } from '../usbtether-control.svelte';

// Which phone is the USB uplink, and the drivers a phone needs. The uplink's row on the page has the
// everyday actions; this is for the first setup and for more than one phone.
let { open = $bindable(false), usb }: { open?: boolean; usb: UsbTetherControl } = $props();

// Close once the change starts: its Keep or Roll back is on the page.
async function use(device: string, kind: string) {
  if (await usb.change(true, device, kind)) open = false;
}
</script>

<Dialog.Root bind:open>
  <Dialog.Content portalProps={{ disabled: typeof window === 'undefined' }}>
    <Dialog.Header>
      <Dialog.Title level={2}>{m.usbtether_title()}</Dialog.Title>
      <Dialog.Description>{m.usbtether_dialog_help()}</Dialog.Description>
    </Dialog.Header>
    <LoadState {...loadView(usb.query)}>
      {#if usb.data}
        {@const st = usb.data}
        <GroupHeading label={m.usbtether_phones()} />
        {#if st.links.length === 0}
          <EmptyState icon={Smartphone} title={m.usbtether_no_phone_title()} text={m.usbtether_no_phone()} />
        {:else}
          <div>
            {#each st.links as link (link.name)}
              <SettingsRow label={link.name} description={link.kind === 'ipheth' && link.carrier === false ? `${phoneLabel(link.kind)} · ${m.usbtether_iphone_hint()}` : phoneLabel(link.kind)}>
                {#snippet control()}
                  {#if link.carrier === null}
                    <Status kind="neutral">{m.dashboard_connectivity_unknown()}</Status>
                  {:else}
                    <Status kind={link.carrier ? 'ok' : 'danger'}>{link.carrier ? m.dashboard_carrier_up() : m.dashboard_carrier_down()}</Status>
                  {/if}
                  {#if st.configured && st.device === link.name}
                    <span class="text-sm text-muted-foreground">{m.wifi_saved_in_use()}</span>
                  {:else}
                    <Button variant="outline" size="sm" type="button" disabled={usb.busy} onclick={() => use(link.name, link.kind)}>{m.usbtether_enable()}</Button>
                  {/if}
                {/snippet}
              </SettingsRow>
            {/each}
          </div>
        {/if}

        <GroupHeading label={m.usbtether_drivers()} />
        {#if st.install_blocked}<div><Status kind="warn">{m.usbtether_install_blocked()}</Status></div>{/if}
        <div>
          {#each [['android', m.usbtether_drivers_android], ['ios', m.usbtether_drivers_ios]] as const as [phone, label] (phone)}
            {@const ds = driverState(st, phone)}
            <SettingsRow label={label()}>
              {#snippet control()}
                {#if ds === 'installed'}
                  <Status kind="ok">{m.usbtether_driver_installed()}</Status>
                {:else}
                  {#if ds === 'unknown'}<Status kind="neutral">{m.dashboard_connectivity_unknown()}</Status>{/if}
                  <Button variant="outline" size="sm" type="button" disabled={usb.installing !== undefined} onclick={() => usb.install(phone)}>
                    {usb.installing === phone ? m.usbtether_installing() : m.usbtether_install()}
                  </Button>
                {/if}
              {/snippet}
            </SettingsRow>
          {/each}
        </div>
        <p class="text-sm text-muted-foreground">{m.usbtether_drivers_help()}</p>
      {/if}
    </LoadState>
  </Dialog.Content>
</Dialog.Root>
