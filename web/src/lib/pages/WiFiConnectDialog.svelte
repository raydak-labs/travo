<script lang="ts">
import Radar from '@lucide/svelte/icons/radar';
import RefreshCw from '@lucide/svelte/icons/refresh-cw';
import { onDestroy, untrack } from 'svelte';
import Button from '#lib/components/ui/button/button.svelte';
import * as Dialog from '#lib/components/ui/dialog';
import type {
  JoinWiFiInputBody,
  Network,
  ScanResult,
  WiFiSummary as WiFiSummaryData,
} from '../api/gen';
import { getGetWiFiProfilesQueryKey, getGetWiFiQueryKey } from '../api/gen';
import { errorCode } from '../api/request';
import { fetchWifiScan, saveWifiProfile } from '../api/wifi';
import { m } from '../paraglide/messages.js';
import { invalidate } from '../query';
import EmptyState from '../ui/EmptyState.svelte';
import LoadState from '../ui/LoadState.svelte';
import type { LoadStatus } from '../ui/load-status';
import { isConnectedNetwork, wifiScanErrorMessage } from '../wifi';
import { saveError } from '../wifi-profiles';
import WiFiJoinDialog from './WiFiJoinDialog.svelte';
import WiFiScanList from './WiFiScanList.svelte';

const idle: LoadStatus = { state: 'ready' };

let {
  open = $bindable(false),
  scanData = $bindable<ScanResult | undefined>(),
  initialScanStatus = idle,
  summary,
  saved,
  summaryStale = false,
  busy,
  joining,
  submit,
}: {
  open?: boolean;
  scanData?: ScanResult;
  initialScanStatus?: LoadStatus;
  summary: WiFiSummaryData | undefined;
  /** SSIDs the router already knows. */
  saved?: string[];
  /** The last summary read failed: `summary` is older than the scan and proves no connection. */
  summaryStale?: boolean;
  busy: boolean;
  joining: boolean;
  submit: (body: JoinWiFiInputBody) => Promise<unknown>;
} = $props();

const request = new AbortController();
// The optional initial value exists for deterministic SSR state tests; normal routes start idle.
// svelte-ignore state_referenced_locally
let scanStatus = $state<LoadStatus>(initialScanStatus);
let selected = $state<Network>();
let joinTrigger = $state<HTMLElement | null>(null);

onDestroy(() => {
  request.abort();
});

// Every opening scans afresh: the list is only useful while it is current. The element that
// opened the picker (the Connect to WiFi button) takes the focus back when the join dialog closes.
let connectTrigger: HTMLElement | null = null;
$effect(() => {
  if (!open) return;
  untrack(() => {
    if (document.activeElement instanceof HTMLElement) connectTrigger = document.activeElement;
    void scan();
  });
});

async function scan() {
  if (scanStatus.state === 'loading') return;
  scanStatus = { state: 'loading' };
  // The summary is not polled; the Connected mark must be as current as the list it is on.
  void invalidate(getGetWiFiQueryKey());
  try {
    const result = await fetchWifiScan(request.signal);
    if (request.signal.aborted) return;
    scanData = result;
    scanStatus = { state: 'ready' };
  } catch (error) {
    if (!request.signal.aborted) {
      scanStatus = { state: 'error', message: wifiScanErrorMessage(error) };
    }
  }
}

// Saving stores credentials only; the live uplink is untouched.
async function saveProfile(body: JoinWiFiInputBody): Promise<string | undefined> {
  try {
    const response = await saveWifiProfile(body, request.signal);
    if (!response.data) return saveError(errorCode(response.error));
    void invalidate(getGetWiFiProfilesQueryKey());
    return undefined;
  } catch {
    return saveError(undefined);
  }
}
</script>

<Dialog.Root bind:open>
<Dialog.Content portalProps={{ disabled: typeof window === "undefined" }}
 class="flex max-h-[85vh] w-[min(92vw,36rem)] flex-col gap-4 rounded-lg border border-border bg-surface p-4 text-fg">
  <div class="flex min-h-8 items-center justify-between gap-3 pr-10">
    <Dialog.Title level={2} class="text-lg font-semibold">{m.wifi_connect()}</Dialog.Title>
    {#if scanStatus.state !== 'error'}
      <Button variant="outline" size="sm" type="button" disabled={scanStatus.state === 'loading'}
        aria-busy={scanStatus.state === 'loading'} onclick={scan}>
        <RefreshCw aria-hidden="true" class={scanStatus.state === 'loading' ? 'animate-spin' : ''} />{m.wifi_scan()}
      </Button>
    {/if}
  </div>
  <Dialog.Description class="text-sm text-muted-foreground">{m.wifi_connect_description()}</Dialog.Description>
  <div class="min-h-0 overflow-y-auto">
    {#if !scanData && scanStatus.state === 'loading'}
      <!-- The Scan button keeps a short label, so the first scan says here that it takes a while. -->
      <div role="status" aria-live="polite" aria-busy="true">
        <EmptyState icon={Radar} title={m.wifi_scanning()} />
      </div>
    {:else}
      <LoadState status={scanStatus} retry={scan} stale={scanData !== undefined}>
        {#if scanData}
          <WiFiScanList {saved} result={scanData} summary={summaryStale ? undefined : summary} join={(network) => { open = false; joinTrigger = connectTrigger; selected = network; }} {busy} />
        {:else}
          <EmptyState icon={Radar} title={m.wifi_scanning()} />
        {/if}
      </LoadState>
    {/if}
  </div>
</Dialog.Content>
</Dialog.Root>

{#if selected}
  <WiFiJoinDialog
    network={selected}
    {summary}
    connected={!summaryStale && isConnectedNetwork(summary, selected)}
    returnFocus={joinTrigger}
    busy={joining}
    {submit}
    save={saveProfile}
    close={() => {
      selected = undefined;
    }}
  />
{/if}
