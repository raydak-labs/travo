<script lang="ts">
import Button from '#lib/components/ui/button/button.svelte';
import * as Dialog from '#lib/components/ui/dialog';
import Label from '#lib/components/ui/label/label.svelte';
import { type APShare, getWiFiAccessPointShare } from '../api/gen';
import { copyField } from '../clipboard';
import { m } from '../paraglide/messages.js';
import Notice from '../ui/Notice.svelte';
import SecretInput from '../ui/SecretInput.svelte';
import { qrPath, wifiJoinText } from '../wifi-share';

// The QR code and password of one access point. The password is read when the dialog opens and
// dropped when it closes: it never enters the query cache.
let { ap, close }: { ap: { section: string; ssid: string } | undefined; close: () => void } =
  $props();

// Outlives `ap`, so the title keeps its name while the dialog fades out.
let ssid = $state('');
let share = $state<APShare>();
let failure = $state<string>();
let copied = $state<boolean>();
const fieldId = $props.id();
let field: HTMLInputElement | null = $state(null);
const code = $derived(share && qrPath(wifiJoinText(share)));

$effect(() => {
  if (!ap) return;
  ssid = ap.ssid;
  const request = new AbortController();
  void read(ap.section, request.signal);
  return () => {
    request.abort();
    share = failure = copied = undefined;
  };
});

async function read(section: string, signal: AbortSignal) {
  const response = await getWiFiAccessPointShare(section, { signal }).catch(() => undefined);
  if (signal.aborted) return;
  if (response?.data) share = response.data;
  else {
    const noKey = response?.error?.code === 'wifi_no_shared_key';
    failure = noKey ? m.wifi_share_no_key() : m.wifi_share_failed();
  }
}
</script>

<Dialog.Root open={ap !== undefined} onOpenChange={(open) => { if (!open) close(); }}>
  <Dialog.Content portalProps={{ disabled: typeof window === 'undefined' }} showCloseButton={false}
    class="w-[min(90vw,22rem)] rounded-lg border border-border bg-surface p-5 text-fg">
    <Dialog.Title level={2} class="text-lg font-semibold break-words">{m.wifi_share_name({ ssid: ssid })}</Dialog.Title>
    <Dialog.Description>{share && !share.key ? m.wifi_share_open() : m.wifi_share_help()}</Dialog.Description>
    {#if failure}
      <Notice tone="danger">{failure}</Notice>
    {:else}
      <!-- White in both themes: many scanners do not read light codes on dark. -->
      <div class="mx-auto aspect-square w-full max-w-56 rounded-md bg-white">
        {#if share && code}
          <svg role="img" aria-label={m.wifi_share_qr({ ssid: share.ssid })} viewBox="0 0 {code.size} {code.size}"
            shape-rendering="crispEdges" class="size-full"><path d={code.path} fill="#000" /></svg>
        {/if}
      </div>
      {#if share?.key}
        <div class="grid gap-2">
<Label for={fieldId}>{m.wifi_share_key()}</Label>
<SecretInput id={fieldId} bind:ref={field} value={share.key} readonly inputClass="font-mono text-sm" autocomplete="off" onfocus={() => field?.select()} />
</div>
      {/if}
    {/if}
    {#if copied === false}<Notice tone="danger">{m.wifi_share_copy_failed()}</Notice>{/if}
    <div class="flex justify-end gap-2">
      {#if share?.key}
        <Button variant="outline" type="button" onclick={async () => { copied = await copyField(field); }}>
          {copied ? m.tokens_copied() : m.tokens_copy()}
        </Button>
      {/if}
      <Button type="button" onclick={close}>{m.tokens_done()}</Button>
    </div>
  </Dialog.Content>
</Dialog.Root>
