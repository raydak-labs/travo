<script lang="ts">
import Button from '#lib/components/ui/button/button.svelte';
import {
  autoAcceptCaptivePortal,
  type DashboardConnectivity,
  enableCaptiveDnsBypass,
  renewCaptiveDhcp,
  restoreCaptiveDns,
} from '../api/gen';
import {
  acceptError,
  acceptMessage,
  captiveError,
  formatCountdown,
  noUplink,
  renewError,
} from '../captive';
import { m } from '../paraglide/messages.js';
import { apiMutation } from '../query';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import Notice from '../ui/Notice.svelte';
import { notify } from '../ui/notify';
import Section from '../ui/Section.svelte';
import Status from '../ui/Status.svelte';

// Shown only when an action exists (captiveCardVisible); refresh re-reads connectivity.
let { info, refresh }: { info: DashboardConnectivity; refresh: () => void } = $props();

const confirm = createConfirm();
const disconnected = $derived(noUplink(info));

async function unwrap(
  action: () => Promise<{ data?: unknown; error?: { code?: string } }>,
  describe = captiveError,
) {
  try {
    const response = await action();
    return response.data ? { data: response.data } : { error: describe(response.error?.code) };
  } catch {
    return { error: describe(undefined) };
  }
}

const actionMutation = apiMutation<
  {
    action: () => Promise<{ data?: unknown; error?: { code?: string } }>;
    done: string;
    describe?: typeof captiveError;
  },
  { data: unknown }
>({
  fn: ({ action, describe }) => unwrap(action, describe),
  success: (_data, { done }) => done,
  onSettled: () => refresh(),
});

// The walk can take up to 30 s: one toast turns from progress into its result.
const autoLoginMutation = apiMutation<void, { outcome: Parameters<typeof acceptMessage>[0] }>({
  fn: async () => {
    try {
      const response = await autoAcceptCaptivePortal();
      if (response.data) return { outcome: response.data.outcome };
      return { error: acceptError(response.error?.code) };
    } catch {
      return { error: acceptError(undefined) };
    }
  },
  toastId: 'captive-accept',
  progress: () => m.captive_accept_running(),
  onSuccess: ({ outcome }) => {
    const result = acceptMessage(outcome);
    notify[result.kind](result.text, 'captive-accept');
  },
  onSettled: () => refresh(),
});

const busy = $derived(actionMutation.isPending || autoLoginMutation.isPending);

function run(
  action: () => Promise<{ data?: unknown; error?: { code?: string } }>,
  done: string,
  describe = captiveError,
) {
  if (busy) return;
  actionMutation.mutate({ action, done, describe });
}

function autoLogin() {
  if (busy) return;
  autoLoginMutation.mutate();
}

// The bypass pauses filtering and VPN DNS, so it is asked first; restoring is the safe side.
async function bypass() {
  const ok = await confirm.ask({
    title: m.captive_bypass_title(),
    description: m.captive_bypass_body(),
    action: m.captive_dns_bypass(),
  });
  if (ok) run(() => enableCaptiveDnsBypass(), m.captive_dns_bypassed());
}
</script>

<Section title={info.internet === 'offline' ? m.dashboard_internet_offline() : m.captive_title()}>
  <div class="flex flex-col items-start gap-3">
    {#if info.internet === 'captive'}
      <Notice tone="warn" class="w-full" title={m.dashboard_internet_captive()}>{m.captive_login_needed()}</Notice>
    {:else if info.internet === 'offline'}
      <Notice tone="warn" class="w-full">{disconnected ? m.captive_error_no_uplink() : m.captive_offline_hint()}</Notice>
    {/if}
    {#if info.captive.pending}
      <Status kind="danger">{m.captive_dns_pending()}</Status>
    {:else if info.captive.dns_bypass}
      <p>
        <Status kind="info">{m.captive_dns_active()}</Status>
        {info.captive.restore_in_seconds === null
          ? m.captive_dns_restores_soon()
          : m.captive_dns_restores_in({ time: formatCountdown(info.captive.restore_in_seconds) })}
      </p>
    {/if}
    {#if info.captive.dhcp_renew === 'blocked'}
      <Status kind="warn">{m.captive_renew_blocked()}</Status>
    {/if}
    <div class="flex flex-wrap gap-2">
      {#if info.internet === 'captive'}
        <Button size="sm" type="button" disabled={busy} onclick={autoLogin}>{m.captive_accept()}</Button>
      {/if}
      {#if info.portal_url}
        <Button size="sm" variant="outline" href={info.portal_url} target="_blank" rel="noopener noreferrer">
          {m.captive_open_login()}
        </Button>
      {/if}
      {#if info.captive.pending}
        <Button size="sm" variant="outline" type="button" disabled={busy} onclick={() => run(() => restoreCaptiveDns(), m.captive_dns_restored())}>
          {m.captive_dns_retry()}
        </Button>
      {:else if info.captive.dns_bypass}
        <Button size="sm" variant="outline" type="button" disabled={busy} onclick={() => run(() => restoreCaptiveDns(), m.captive_dns_restored())}>
          {m.captive_dns_restore()}
        </Button>
      {:else}
        <Button size="sm" variant={info.internet === 'offline' ? 'default' : 'outline'} type="button" disabled={busy} onclick={bypass}>
          {m.captive_dns_bypass()}
        </Button>
      {/if}
      {#if info.captive.dhcp_renew !== 'not_applicable' && !disconnected}
        <Button size="sm" variant="outline" type="button" disabled={busy} onclick={() => run(() => renewCaptiveDhcp(), m.captive_renew_done(), renewError)}>
          {info.captive.dhcp_renew === 'blocked' ? m.captive_renew_retry() : m.captive_renew()}
        </Button>
      {/if}
    </div>
  </div>
</Section>

<ConfirmDialog {confirm} />
