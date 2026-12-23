<script lang="ts">
import RefreshCw from '@lucide/svelte/icons/refresh-cw';
import { onDestroy, onMount, type Snippet } from 'svelte';
import Button from '#lib/components/ui/button/button.svelte';
import {
  confirmTransaction,
  getGetWiFiProfilesQueryKey,
  getGetWiFiQueryKey,
  getGetWiFiReconnectQueryKey,
  getTransaction,
  type JoinWiFiInputBody,
  rollbackTransaction,
  type ScanResult,
  type Sta,
  type TxnBody,
  type WiFiProfileSummary,
} from '../api/gen';
import { errorCode } from '../api/request';
import {
  disconnectWifiUplink,
  fetchWifi,
  fetchWifiProfiles,
  fetchWifiReconnect,
  forgetWifiProfile,
  joinWifi,
  reorderWifiProfiles,
  selectWifiProfile,
} from '../api/wifi';
import { dashboardEvents } from '../dashboard-events.svelte';
import { m } from '../paraglide/messages.js';
import { apiQuery, invalidate, loadView } from '../query';
import Columns from '../ui/Columns.svelte';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import LoadState from '../ui/LoadState.svelte';
import type { LoadStatus } from '../ui/load-status';
import { notify } from '../ui/notify';
import PageHeader from '../ui/PageHeader.svelte';
import Section from '../ui/Section.svelte';
import { transactionToast } from '../ui/transaction-toast.svelte';
import { type JoinEvent, type JoinState, joinPhase, reduceJoin } from '../wifi-join';
import { savedChangeError } from '../wifi-profiles';
import WiFiAccessPoints from './WiFiAccessPoints.svelte';
import WiFiConnectDialog from './WiFiConnectDialog.svelte';
import WiFiReconnect from './WiFiReconnect.svelte';
import WiFiSavedUplinks from './WiFiSavedUplinks.svelte';
import WiFiScheduleCard from './WiFiScheduleCard.svelte';
import WiFiSetupCard from './WiFiSetupCard.svelte';
import WiFiUplinkMAC from './WiFiUplinkMAC.svelte';
import WiFiUplinkStatus from './WiFiUplinkStatus.svelte';

// `access` is the WiFi page (networks this router offers); `uplink` is the WiFi part of the
// Internet page (networks it joins). Both share the join/AP transaction handling below.
let {
  part = 'access',
  connectOpen = $bindable(false),
  initialScanStatus,
  initialScanData,
  order,
  others,
}: {
  part?: 'access' | 'uplink';
  /** Sections of the Internet page that stand among the WiFi ones: under the saved uplinks, and beside them. */
  order?: Snippet;
  others?: Snippet;
  // The Connect to WiFi dialog (uplink part): scan, then pick a network to join.
  connectOpen?: boolean;
  initialScanStatus?: LoadStatus;
  initialScanData?: ScanResult;
} = $props();

const summary = apiQuery(() => getGetWiFiQueryKey(), fetchWifi);
const uplinkPart = () => part === 'uplink';
const profiles = apiQuery(
  () => getGetWiFiProfilesQueryKey(),
  fetchWifiProfiles,
  undefined,
  uplinkPart,
);
// The worker ticks every minute; a 30 s poll shows each attempt within one tick.
const reconnect = apiQuery(
  () => getGetWiFiReconnectQueryKey(),
  fetchWifiReconnect,
  30_000,
  uplinkPart,
);
const request = new AbortController();
// The optional initial values exist for deterministic SSR state tests; normal routes start idle.
// svelte-ignore state_referenced_locally
let scanData = $state<ScanResult | undefined>(initialScanData);

onDestroy(() => {
  request.abort();
  activePoll?.abort();
});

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

function submitJoin(body: JoinWiFiInputBody) {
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
    const response = await getTransaction(id, { signal: pollRequest.signal });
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
  void invalidate(
    getGetWiFiQueryKey(),
    getGetWiFiProfilesQueryKey(),
    getGetWiFiReconnectQueryKey(),
  );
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
    const response = await operation(joining.transaction.id, { signal: request.signal });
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
      notify.error(savedChangeError(errorCode(response.error)));
    } else if (done) notify.success(done);
    await invalidate(getGetWiFiProfilesQueryKey());
  } catch {
    if (!request.signal.aborted) notify.error(savedChangeError(undefined));
  } finally {
    profileBusy = false;
  }
}
</script>

{#if part === 'access'}
<div class="flex flex-col gap-8">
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

  <Columns>
    {#snippet first()}
  <Section title={m.wifi_aps_title()} description={m.wifi_aps_description()}>
    {#if summary.isError}<LoadState {...loadView(summary)}><span></span></LoadState>{/if}
    {#key apVersion}
      <WiFiAccessPoints {...{ busy, apply: submitAP }} live={summary.data} />
    {/key}
  </Section>
    {/snippet}
    {#snippet second()}
      <WiFiScheduleCard />
    {/snippet}
  </Columns>
</div>
{:else}
<Columns>
  {#snippet first()}
  <Section title={m.wifi_uplink_title()} description={m.wifi_uplink_description()}>
    <LoadState {...loadView(summary)}>
      {#if summary.data}
        <WiFiUplinkStatus stas={summary.data.stas} live={dashboardEvents.uplinks.data?.uplinks.find((u) => u.name === 'wwan')} liveStale={dashboardEvents.uplinks.status.state === 'error'} {busy} disconnect={disconnectUplink} />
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
  {@render order?.()}
  {/snippet}
  {#snippet second()}
  {@render others?.()}
  <Section title={m.wifi_mac_title()} description={m.wifi_mac_description()}>
    {#key apVersion}
      <WiFiUplinkMAC {...{ busy, apply: submitChange }} />
    {/key}
  </Section>
  {/snippet}
</Columns>
{/if}

<WiFiConnectDialog
  saved={profiles.data?.profiles.map((p) => p.ssid)}
  bind:open={connectOpen}
  bind:scanData
  {initialScanStatus}
  summary={summary.data}
  summaryStale={summary.isError}
  {busy}
  joining={joining.state === 'joining'}
  submit={submitJoin}
/>
<ConfirmDialog confirm={dialog} />
