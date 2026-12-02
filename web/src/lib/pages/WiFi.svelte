<script lang="ts">
import Radar from '@lucide/svelte/icons/radar';
import RefreshCw from '@lucide/svelte/icons/refresh-cw';
import { onDestroy, onMount, untrack } from 'svelte';
import Button from '$lib/components/ui/button/button.svelte';
import * as Dialog from '$lib/components/ui/dialog';
import {
  confirmTransaction,
  getTransaction,
  type JoinWiFiData,
  type Network,
  rollbackTransaction,
  type ScanResult,
  type Sta,
  type TxnBody,
  type WiFiProfileSummary,
} from '../api/gen';
import {
  getWiFiProfilesQueryKey,
  getWiFiQueryKey,
  getWiFiReconnectQueryKey,
} from '../api/gen/@tanstack/svelte-query.gen';
import {
  disconnectWifiUplink,
  fetchWifi,
  fetchWifiProfiles,
  fetchWifiReconnect,
  fetchWifiScan,
  forgetWifiProfile,
  joinWifi,
  reorderWifiProfiles,
  saveWifiProfile,
  selectWifiProfile,
} from '../api/wifi';
import { m } from '../paraglide/messages.js';
import { apiQuery, invalidate, loadView } from '../query';
import CardGrid from '../ui/CardGrid.svelte';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import EmptyState from '../ui/EmptyState.svelte';
import LoadState from '../ui/LoadState.svelte';
import type { LoadStatus } from '../ui/load-status';
import { notify } from '../ui/notify';
import PageHeader from '../ui/PageHeader.svelte';
import Section from '../ui/Section.svelte';
import { transactionToast } from '../ui/transaction-toast.svelte';
import { wifiScanErrorMessage } from '../wifi';
import { type JoinEvent, type JoinState, joinPhase, reduceJoin } from '../wifi-join';
import { savedChangeError, saveError } from '../wifi-profiles';
import WiFiAccessPoints from './WiFiAccessPoints.svelte';
import WiFiJoinDialog from './WiFiJoinDialog.svelte';
import WiFiReconnect from './WiFiReconnect.svelte';
import WiFiSavedUplinks from './WiFiSavedUplinks.svelte';
import WiFiScanList from './WiFiScanList.svelte';
import WiFiScheduleCard from './WiFiScheduleCard.svelte';
import WiFiSetupCard from './WiFiSetupCard.svelte';
import WiFiSummary from './WiFiSummary.svelte';
import WiFiUplinkMAC from './WiFiUplinkMAC.svelte';
import WiFiUplinkStatus from './WiFiUplinkStatus.svelte';

const idle: LoadStatus = { state: 'ready' };
// `access` is the WiFi page (networks this router offers); `uplink` is the WiFi part of the
// Internet page (networks it joins). Both share the join/AP transaction handling below.
let {
  part = 'access',
  connectOpen = $bindable(false),
  initialScanStatus = idle,
  initialScanData,
}: {
  part?: 'access' | 'uplink';
  // The Connect to WiFi dialog (uplink part): scan, then pick a network to join.
  connectOpen?: boolean;
  initialScanStatus?: LoadStatus;
  initialScanData?: ScanResult;
} = $props();

const summary = apiQuery(() => getWiFiQueryKey(), fetchWifi);
const uplinkPart = () => part === 'uplink';
const profiles = apiQuery(
  () => getWiFiProfilesQueryKey(),
  fetchWifiProfiles,
  undefined,
  uplinkPart,
);
// The worker ticks every minute; a 30 s poll shows each attempt within one tick.
const reconnect = apiQuery(
  () => getWiFiReconnectQueryKey(),
  fetchWifiReconnect,
  30_000,
  uplinkPart,
);
const request = new AbortController();
// The optional initial values exist for deterministic SSR state tests; normal routes start idle.
// svelte-ignore state_referenced_locally
let scanStatus = $state<LoadStatus>(initialScanStatus);
// svelte-ignore state_referenced_locally
let scanData = $state<ScanResult | undefined>(initialScanData);

onDestroy(() => {
  request.abort();
  activePoll?.abort();
});

let selected = $state<Network>();
let joinTrigger = $state<HTMLElement | null>(null);
let joining = $state<JoinState>({ state: 'idle' });
let commandPending = $state(false);
let activePoll: AbortController | undefined;
let apVersion = $state(0);
// While the lockout dialog is open, the refusal is the dialog's to report.
let askingLockout = $state(false);
const dialog = createConfirm();
const busy = $derived(
  joining.state === 'joining' || joining.state === 'pending' || joining.state === 'restoring',
);
transactionToast(
  'wifi-change',
  () => (askingLockout ? { phase: 'idle' } : joinPhase(joining, commandPending)),
  (ok) => void settle(ok),
);

// A refused lockout risk can be resent with acknowledge_lockout (invariants §2).
async function offerLockoutOverride(resend: () => void) {
  askingLockout = true;
  const ok = await dialog.ask({
    title: m.wifi_lockout_title(),
    description: m.wifi_lockout_body(),
    action: m.wifi_join_anyway(),
    tone: 'danger',
  });
  askingLockout = false;
  if (ok && !request.signal.aborted) resend();
}

function failure(error: { code?: string } | undefined) {
  joining = reduceJoin(joining, { type: 'failure', code: error?.code ?? '' });
}

type Send = () => Promise<{ data?: TxnBody; error?: { code?: string } }>;
// What the toast names while the request runs: the network, and which kind of change it is.
type Start = Omit<Extract<JoinEvent, { type: 'start' }>, 'type'>;

async function submit(start: Start, send: Send, acknowledge?: () => void) {
  joining = reduceJoin(joining, { type: 'start', ...start });
  try {
    const response = await send();
    if (request.signal.aborted) return;
    if (response.data) {
      const now = performance.now();
      joining = reduceJoin(joining, { type: 'transaction', transaction: response.data, now });
      // The daemon may answer with a settled transaction (a failed probe already rolled back).
      refreshIfSettled();
    } else {
      if (response.error?.code === 'wifi_lockout_risk' && acknowledge) {
        void offerLockoutOverride(acknowledge);
      }
      failure(response.error);
      // The uplink is already gone (another tab, the reconnect worker): show that.
      if (response.error?.code === 'wifi_no_uplink') refreshAfterChange();
    }
  } catch {
    if (!request.signal.aborted) failure(undefined);
  }
}

function submitJoin(body: JoinWiFiData['body']) {
  // A join that moves the AP can be refused for lockout; "Apply anyway" resends acknowledged.
  return submit(
    { ssid: body.ssid },
    () => joinWifi(body, request.signal),
    () =>
      submit({ ssid: body.ssid }, () =>
        joinWifi({ ...body, acknowledge_lockout: true }, request.signal),
      ),
  );
}

function selectProfile(profile: WiFiProfileSummary) {
  return submit({ ssid: profile.ssid }, () => selectWifiProfile(profile.id, request.signal));
}

// A guarded change without lockout risk, e.g. the uplink MAC policy.
function submitChange(label: string, send: Send) {
  return submit({ ssid: label, ap: true }, send);
}

// AP and guest edits: send(acknowledge) builds the request; a lockout refusal offers a resend.
function submitAP(ssid: string, send: (acknowledge: boolean) => Send) {
  return submit({ ssid, ap: true }, send(false), () => submit({ ssid, ap: true }, send(true)));
}

// Disconnect turns WiFi internet off, so it asks first; a lockout refusal offers the resend.
async function disconnectUplink(sta: Sta) {
  const ok = await dialog.ask({
    title: m.wifi_disconnect_confirm_title(),
    description: m.wifi_disconnect_confirm_body(),
    action: m.wifi_disconnect_action(),
    tone: 'danger',
  });
  if (!ok || request.signal.aborted) return;
  const start = { ssid: sta.ssid, disconnect: true };
  void submit(
    start,
    () => disconnectWifiUplink(undefined, request.signal),
    () => submit(start, () => disconnectWifiUplink({ acknowledge_lockout: true }, request.signal)),
  );
}

async function poll() {
  if (
    activePoll ||
    commandPending ||
    (joining.state !== 'pending' && joining.state !== 'restoring')
  )
    return;
  const id = joining.transaction.id;
  const pollRequest = new AbortController();
  activePoll = pollRequest;
  const timeout = setTimeout(() => pollRequest.abort(), 4000);
  try {
    const response = await getTransaction({ path: { id }, signal: pollRequest.signal });
    if (
      pollRequest.signal.aborted ||
      activePoll !== pollRequest ||
      !('transaction' in joining) ||
      joining.transaction.id !== id
    )
      return;
    if (response.data) {
      joining = reduceJoin(joining, {
        type: 'transaction',
        transaction: response.data,
        now: performance.now(),
      });
      // An expired window rolls back on its own; the uplink and APs may have changed.
      refreshIfSettled();
    } else if (response.response?.status === 404) {
      // The outcome is unknown (a lost confirm also ends here), so reread what may have changed.
      failure(response.error);
      refreshAfterChange();
    }
  } catch {
    // A transient read failure does not prove an outcome.
  } finally {
    clearTimeout(timeout);
    if (activePoll === pollRequest) activePoll = undefined;
  }
}

// A settled change may have moved the uplink or the APs: reread every card that shows them.
// The remount (apVersion) also drops the cards' unsaved drafts so they refill from the reread.
function refreshAfterChange() {
  void invalidate(getWiFiQueryKey(), getWiFiProfilesQueryKey());
  apVersion++;
}

function refreshIfSettled() {
  if (joining.state !== 'pending' && joining.state !== 'restoring') refreshAfterChange();
}

async function settle(confirm: boolean) {
  if (commandPending || joining.state !== 'pending') return;
  commandPending = true;
  activePoll?.abort();
  activePoll = undefined;
  const operation = confirm ? confirmTransaction : rollbackTransaction;
  try {
    const response = await operation({
      path: { id: joining.transaction.id },
      signal: request.signal,
    });
    if (request.signal.aborted) return;
    if (response.data) {
      joining = reduceJoin(joining, {
        type: 'transaction',
        transaction: response.data,
        now: performance.now(),
      });
      refreshAfterChange();
    } else if (response.error?.code === 'restoring' || response.error?.code === 'rollback_failed') {
      joining = { ...joining, state: response.error.code };
      refreshIfSettled();
    }
  } catch {
    // Keep reading the transaction until the daemon reports the result.
  } finally {
    commandPending = false;
  }
}

onMount(() => {
  const statusTimer = setInterval(() => {
    void poll();
  }, 2000);
  return () => clearInterval(statusTimer);
});

let profileBusy = $state(false);

async function changeProfiles(
  send: () => Promise<{ data?: unknown; error?: unknown }>,
  done?: string,
) {
  if (profileBusy) return;
  profileBusy = true;
  try {
    const response = await send();
    if (request.signal.aborted) return;
    if (!response.data) {
      notify.error(savedChangeError((response.error as { code?: string } | undefined)?.code));
    } else if (done) notify.success(done);
    await invalidate(getWiFiProfilesQueryKey());
  } catch {
    if (!request.signal.aborted) notify.error(savedChangeError(undefined));
  } finally {
    profileBusy = false;
  }
}

// Saving stores credentials only; the live uplink is untouched.
async function saveProfile(body: JoinWiFiData['body']): Promise<string | undefined> {
  try {
    const response = await saveWifiProfile(body, request.signal);
    if (!response.data) return saveError((response.error as { code?: string } | undefined)?.code);
    void invalidate(getWiFiProfilesQueryKey());
    return undefined;
  } catch {
    return saveError(undefined);
  }
}

// Every opening scans afresh: the list is only useful while it is current. The element that
// opened the picker (the Connect to WiFi button) takes the focus back when the join dialog closes.
let connectTrigger: HTMLElement | null = null;
$effect(() => {
  if (!connectOpen) return;
  untrack(() => {
    if (document.activeElement instanceof HTMLElement) connectTrigger = document.activeElement;
    void scan();
  });
});

async function scan() {
  if (scanStatus.state === 'loading') return;
  scanStatus = { state: 'loading' };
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
</script>

{#if part === 'access'}
<div class="flex flex-col gap-6">
  <PageHeader title={m.nav_wifi()} description={m.wifi_page_description()}>
    {#snippet actions()}
      {#if summary.isSuccess}
        <Button variant="outline" size="sm" type="button" disabled={summary.isFetching} onclick={() => void summary.refetch()}>
          <RefreshCw aria-hidden="true" />{m.wifi_refresh()}
        </Button>
      {/if}
    {/snippet}
  </PageHeader>

  {#key apVersion}
    <WiFiSetupCard {...{ busy, apply: submitChange }} />
  {/key}

  <LoadState {...loadView(summary)}>
    {#if summary.data}
      <WiFiSummary data={summary.data} />
    {/if}
  </LoadState>

  <CardGrid cols={2}>
  <Section title={m.wifi_aps_title()}>
    {#key apVersion}
      <WiFiAccessPoints {...{ busy, apply: submitAP }} />
    {/key}
  </Section>
  <Section title={m.wifi_schedule_title()}>
    <WiFiScheduleCard />
  </Section>
  </CardGrid>
</div>
{:else}
<div class="flex flex-col gap-6">
  <Section title={m.wifi_uplink_title()}>
    <LoadState {...loadView(summary)}>
      {#if summary.data}
        <WiFiUplinkStatus stas={summary.data.stas} {busy} disconnect={disconnectUplink} />
      {/if}
    </LoadState>
  </Section>
  <Section title={m.wifi_saved_title()} description={m.wifi_saved_description()}>
    <WiFiReconnect status={loadView(reconnect).status} data={reconnect.data} profiles={profiles.data?.profiles ?? []}
      scan={scanData} joinBusy={busy} select={selectProfile} />
    <LoadState {...loadView(profiles)}>
      {#if profiles.data}
        <WiFiSavedUplinks
          list={profiles.data}
          busy={profileBusy}
          joinBusy={busy}
          reorder={(ids) => changeProfiles(() => reorderWifiProfiles(ids, request.signal))}
          forget={(profile) =>
            changeProfiles(
              () => forgetWifiProfile(profile.id, request.signal),
              m.wifi_saved_forgotten({ ssid: profile.ssid }),
            )}
          select={selectProfile}
        />
      {/if}
    </LoadState>
  </Section>
  <Section title={m.wifi_mac_title()} description={m.wifi_mac_description()}>
    {#key apVersion}
      <WiFiUplinkMAC {...{ busy, apply: submitChange }} />
    {/key}
  </Section>
</div>
{/if}

<Dialog.Root bind:open={connectOpen}>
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
          <WiFiScanList result={scanData} join={(network) => { connectOpen = false; joinTrigger = connectTrigger; selected = network; }} {busy} />
        {:else}
          <EmptyState icon={Radar} title={m.wifi_scanning()} />
        {/if}
      </LoadState>
    {/if}
  </div>
</Dialog.Content>
</Dialog.Root>

{#if selected}
  <WiFiJoinDialog {...{ network: selected, summary: summary.data, returnFocus: joinTrigger, busy: joining.state === 'joining', submit: submitJoin, save: saveProfile, close: () => { selected = undefined; } }} />
{/if}
<ConfirmDialog confirm={dialog} />
