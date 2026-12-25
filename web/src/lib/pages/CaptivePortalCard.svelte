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
import { href } from '../router';
import ConfirmDialog from '../ui/ConfirmDialog.svelte';
import { createConfirm } from '../ui/confirm.svelte';
import Notice from '../ui/Notice.svelte';
import { notify } from '../ui/notify';
import Status from '../ui/Status.svelte';

// Shown only when an action exists (captiveCardVisible); refresh re-reads connectivity.
let {
  info,
  refresh,
  network,
  lanBlocked = false,
}: {
  info: DashboardConnectivity;
  refresh: () => void;
  /** Name of the WiFi network in use. */
  network?: string | null;
  /** The kill switch blocks every LAN device, so none of them can open the login page. */
  lanBlocked?: boolean;
} = $props();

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
      return { error: acceptError(response.error?.code, lanBlocked) };
    } catch {
      return { error: acceptError(undefined, lanBlocked) };
    }
  },
  toastId: 'captive-accept',
  progress: () => m.captive_accept_running(),
  onSuccess: ({ outcome }) => {
    const result = acceptMessage(outcome, lanBlocked);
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

{#snippet dnsAndRenew()}
  {#if info.captive.pending}
    <Button size="sm" variant="outline" type="button" disabled={busy} onclick={() => run(() => restoreCaptiveDns(), m.captive_dns_restored())}>
      {m.captive_dns_retry()}
    </Button>
  {:else if info.captive.dns_bypass}
    <Button size="sm" variant="outline" type="button" disabled={busy} onclick={() => run(() => restoreCaptiveDns(), m.captive_dns_restored())}>
      {m.captive_dns_restore()}
    </Button>
  {:else if !disconnected}
    <Button size="sm" variant={info.internet === 'offline' ? 'default' : 'outline'} type="button" disabled={busy} onclick={bypass}>
      {m.captive_dns_bypass()}
    </Button>
  {/if}
  {#if info.captive.dhcp_renew !== 'not_applicable' && !disconnected}
    <Button size="sm" variant="outline" type="button" disabled={busy} onclick={() => run(() => renewCaptiveDhcp(), lanBlocked ? m.captive_renew_done_kill_switch() : m.captive_renew_done(), renewError)}>
      {info.captive.dhcp_renew === 'blocked' ? m.captive_renew_retry() : m.captive_renew()}
    </Button>
  {/if}
{/snippet}

<!-- Only the headline is announced: the countdown below changes every few seconds. -->
<Notice role="group" tone={info.internet === 'online' && !info.captive.pending && info.captive.dhcp_renew !== 'blocked' ? 'info' : 'warn'}
  title={info.internet === 'offline' ? m.dashboard_internet_offline() : m.captive_title()}>
  <div class="flex flex-col items-start gap-2">
    {#if info.internet === 'captive'}
      <div role="alert">{network ? m.captive_login_needed_at({ network }) : m.captive_login_needed()}</div>
      {#if lanBlocked}<div>{m.captive_kill_switch()}</div>{/if}
      <div class="flex flex-wrap gap-2">
        <Button size="sm" type="button" disabled={busy} onclick={autoLogin}>{m.captive_accept()}</Button>
        {#if lanBlocked}
          <Button size="sm" variant="outline" class="no-underline!" href={href('/vpn')}>{m.vpn_kill_open()}</Button>
          {@render dnsAndRenew()}
        {:else if info.portal_url}
          <Button size="sm" variant="outline" class="no-underline!" href={info.portal_url} target="_blank" rel="noopener noreferrer">
            {m.captive_open_login()}
          </Button>
        {/if}
      </div>
    {:else if info.internet === 'offline'}
      <div role="alert">{disconnected ? m.captive_error_no_uplink() : network ? m.captive_offline_hint_at({ network }) : m.captive_offline_hint()}</div>
      {#if lanBlocked}<div>{m.captive_kill_switch_offline()}</div>{/if}
    {/if}
    {#if info.captive.pending}
      <Status kind="danger">{m.captive_dns_pending()}</Status>
    {:else if info.captive.dns_bypass}
      <div>
        {m.captive_dns_active()}
        {info.captive.restore_in_seconds === null
          ? m.captive_dns_restores_soon()
          : m.captive_dns_restores_in({ time: formatCountdown(info.captive.restore_in_seconds) })}
      </div>
    {/if}
    {#if info.captive.dhcp_renew === 'blocked'}<div>{m.captive_renew_blocked()}</div>{/if}
    {#if !(info.internet === 'captive' && lanBlocked)}
    <div class="flex flex-wrap items-center gap-2">
      {#if info.internet === 'captive'}<span class="text-muted-foreground max-sm:w-full">{m.captive_no_page()}</span>{/if}
      {@render dnsAndRenew()}
      {#if info.internet === 'offline' && lanBlocked}
        <Button size="sm" variant="outline" class="no-underline!" href={href('/vpn')}>{m.vpn_kill_open()}</Button>
      {/if}
    </div>
    {/if}
  </div>
</Notice>

<ConfirmDialog {confirm} />
