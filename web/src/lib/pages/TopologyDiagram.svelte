<script lang="ts">
import Cable from '@lucide/svelte/icons/cable';
import Monitor from '@lucide/svelte/icons/monitor';
import RouterIcon from '@lucide/svelte/icons/router';
import Smartphone from '@lucide/svelte/icons/smartphone';
import Wifi from '@lucide/svelte/icons/wifi';
import Skeleton from '#lib/components/ui/skeleton/skeleton.svelte';
import type { DashboardUplinks, SystemInfoBody } from '../api/gen';
import { formatBitRate, formatBytes, formatUptime } from '../format';
import { m } from '../paraglide/messages.js';
import { href } from '../router';
import type { SourceState, TopologyModel, TopologySource, UplinkName } from '../topology';
import {
  clientsSummary,
  internetChip,
  routerSummary,
  shortSourceLabel,
  sourceChip,
  sourceLabel,
  sourceSummary,
  tailscaleChip,
  vpnChip,
} from '../topology-labels';
import LoadState from '../ui/LoadState.svelte';
import type { LoadStatus } from '../ui/load-status';
import MapBadge from '../ui/MapBadge.svelte';
import MapDetails from '../ui/MapDetails.svelte';
import Status from '../ui/Status.svelte';
import type { StatusKind } from '../ui/status';
import { uplinkFacts } from '../uplink-facts';
import { bandLabel } from '../wifi';

// The dashboard map in the original Travo look: the router in the exact middle, uplinks and client
// counts at the same distance left and right of it, thin curved links between them. The width of
// the map decides how much text shows: names and states under the icons on a phone, beside them
// with network and rate from 34rem, signal and bands too from 42rem. The rest is in the details of a node
// (docs/web-ui.md "Dashboard network map").
type Part = 'uplinks' | 'connectivity' | 'throughput' | 'clients';
let {
  model,
  status,
  uplinks,
  resources,
  retry,
  ipv6,
  lanBlocked = false,
}: {
  model: TopologyModel;
  status: Record<Part, LoadStatus> & { vpn?: LoadStatus };
  uplinks?: DashboardUplinks;
  resources?: SystemInfoBody;
  /** Rereads a part whose first read failed. */
  retry: Record<'uplinks' | 'clients', () => void>;
  /** IPv6 on the LAN; undefined while unknown, which hides the badge. */
  ipv6?: boolean;
  /** The kill switch cuts the clients off while the tunnel is down. */
  lanBlocked?: boolean;
} = $props();

const captionId = $props.id();
const icons: Record<UplinkName, typeof Wifi> = { wan: Cable, wwan: Wifi, usbtether: Smartphone };

// Geometry: --x is the distance of both icon columns from their edge, y is in percent of the
// height. The svg spans the space between the columns, so links end in icon centres at any width.
const rowY = (i: number, count: number) => ((i + 0.5) / count) * 100;
const curve = (x1: number, y1: number, x2: number, y2: number) => {
  const mid = (x1 + x2) / 2;
  return `M ${x1} ${y1} C ${mid} ${y1}, ${mid} ${y2}, ${x2} ${y2}`;
};
// Under the icon, or beside it on the side that faces away from the router.
const text =
  'absolute top-full left-1/2 mt-1.5 w-max max-w-[calc(var(--x)*2-0.25rem)] -translate-x-1/2 text-center text-xs @min-[34rem]/map:top-1/2 @min-[34rem]/map:mt-0 @min-[34rem]/map:max-w-[calc(var(--x)-2.25rem)] @min-[34rem]/map:translate-x-0 @min-[34rem]/map:-translate-y-1/2 @min-[34rem]/map:text-sm';
const textLeft = `${text} @min-[34rem]/map:right-full @min-[34rem]/map:left-auto @min-[34rem]/map:mr-3 @min-[34rem]/map:text-right`;
const textRight = `${text} @min-[34rem]/map:left-full @min-[34rem]/map:ml-3 @min-[34rem]/map:text-left`;
// In px: with a larger browser font the text grows, the icons keep their distance.
const node = 'flex size-[48px] items-center justify-center rounded-lg border bg-card';
const rawUplink = (name: UplinkName) => uplinks?.uplinks.find((u) => u.name === name);

// Stale: the part has a known value but its source is reloading or failed (docs/web-ui.md).
const refreshing = (s: LoadStatus) => s.state !== 'ready';
const sourcesKnown = $derived(model.sources.some((s) => s.state !== 'unknown'));
// States come from uplinks and connectivity; a throughput failure only makes the rates stale.
const sourcesStale = $derived(
  sourcesKnown && [status.uplinks, status.connectivity].some(refreshing),
);
const ratesStale = $derived(refreshing(status.throughput));
const routerStale = $derived(
  (model.internet !== 'unknown' && refreshing(status.connectivity)) ||
    (model.vpn !== 'unknown' && status.vpn !== undefined && refreshing(status.vpn)),
);
const clientsStale = $derived(model.clients !== null && refreshing(status.clients));
const firstLoad = $derived(
  !sourcesKnown &&
    model.clients === null &&
    status.uplinks.state === 'loading' &&
    status.clients.state === 'loading',
);

const clientRows = $derived([
  {
    key: 'wifi',
    icon: Wifi,
    count: model.clients?.wifi,
    text: (count: number) => m.topology_clients_wifi({ count }),
  },
  {
    key: 'lan',
    icon: Monitor,
    count: model.clients?.lan,
    text: (count: number) => m.topology_clients_lan({ count }),
  },
]);
// The active uplink without internet is a problem, not a green line.
const look = (source: TopologySource): SourceState | 'warn' =>
  source.state === 'active' && sourceChip(source.state, model.uplinkInternet).kind === 'warn'
    ? 'warn'
    : source.state;
// Traffic worth showing: above the keep-alives of an idle uplink, and never from an old reading.
const FLOW_BITS = 8_000;
const flows = (source: TopologySource) =>
  !ratesStale &&
  source.state === 'active' &&
  (source.rate?.rxBitsPerSecond ?? 0) + (source.rate?.txBitsPerSecond ?? 0) >= FLOW_BITS;
// Without internet the clients have none either; their label says so only when the kill switch is
// the cause, because the uplink or the notice above the map names any other.
const cutOff = $derived(lanBlocked || model.internet === 'offline' || model.internet === 'captive');
const clientLink = (count: number | undefined): SourceState | 'warn' => {
  if (count === undefined) return 'unknown';
  if (count === 0) return 'down';
  return cutOff ? 'warn' : 'active';
};
const routerDot = $derived(
  { online: 'active', captive: 'warn', offline: 'warn', unknown: 'down' }[model.internet],
);
// Dims an old value; the tiles stay opaque so the links do not shine through.
const dim = (stale: boolean) => (stale ? 'opacity-60' : '');
</script>

{#snippet staleMark(stale: boolean)}
  {#if stale}<Status kind="stale">{m.load_stale()}</Status>{/if}
{/snippet}

{#snippet facts(rows: [string, string][])}
  <dl class="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1">
    {#each rows as [label, value] (label)}
      <dt class="text-muted-foreground">{label}</dt>
      <dd class="text-right break-words">{value}</dd>
    {/each}
  </dl>
{/snippet}

{#if firstLoad}
  <Skeleton class="h-96 w-full" />
{:else}
  {#each [{ part: 'uplinks', known: sourcesKnown }, { part: 'clients', known: model.clients !== null }] as const as { part, known } (part)}
    {#if !known && status[part].state === 'error'}
      <LoadState status={status[part]} retry={retry[part]}><span></span></LoadState>
    {/if}
  {/each}
  <figure class="@container/map m-0" aria-labelledby={captionId}>
    <figcaption id={captionId} class="sr-only">{m.topology_label()}</figcaption>
    <ul class="sr-only" data-testid="topology-summary">
      {#each model.sources as source (source.name)}<li>{sourceSummary(source, model.uplinkInternet)}</li>{/each}
      <li>{routerSummary(model)}</li>
      <li>{clientsSummary(model.clients, cutOff)}</li>
    </ul>

    <div class="relative mb-4 h-96 [--x:14cqw] @min-[34rem]/map:mb-0 @min-[34rem]/map:h-78 @min-[34rem]/map:[--x:26cqw]">
      <svg aria-hidden="true" class="absolute inset-y-0 left-(--x) h-full w-[calc(100%-var(--x)*2)]" viewBox="0 0 100 100" preserveAspectRatio="none">
        {#each model.sources as source, i (source.name)}
          {#if source.state !== 'not_configured'}
            <path
              d={curve(0, rowY(i, model.sources.length), 50, 50)}
              class="topology-link topology-link-{look(source)}"
              vector-effect="non-scaling-stroke"
            />
            {#if flows(source)}
              <path d={curve(0, rowY(i, model.sources.length), 50, 50)} class="topology-flow topology-link-{look(source)}" vector-effect="non-scaling-stroke" />
            {/if}
          {/if}
        {/each}
        {#each clientRows as row, i (row.key)}
          <path
            d={curve(50, 50, 100, rowY(i, clientRows.length))}
            class="topology-link topology-link-{clientLink(row.count)}"
            vector-effect="non-scaling-stroke"
          />
        {/each}
      </svg>

      <ul data-part="sources">
        {#each model.sources as source, i (source.name)}
          {@const Icon = icons[source.name]}
          {@const muted = source.state === 'not_configured'}
          <!-- The uplink in use is the loudest text of the map. -->
          {@const live = source.state === 'active'}
          {@const raw = rawUplink(source.name)}
          {@const chip = sourceChip(source.state, model.uplinkInternet)}
          <!-- A phone names the network instead of "Active", which the colour and the line say already. -->
          {@const network = look(source) === 'active' ? raw?.ssid : undefined}
          <li
            class="absolute left-(--x) -translate-1/2"
            style="top: {rowY(i, model.sources.length)}%"
            data-state={source.state}
          >
            <MapDetails href={href('/internet')} class="relative {node} {live ? `topology-node-${look(source)}` : 'border-border text-muted-foreground'}">
              <Icon aria-hidden="true" size={22} class={dim(sourcesStale)} />
              <span class="absolute -top-1 -right-1 size-2.5 rounded-full ring-2 ring-card topology-dot-{look(source)}" aria-hidden="true"></span>
              <span class="{textLeft} text-muted-foreground {dim(sourcesStale)}">
                <span class="flex flex-col items-center @min-[34rem]/map:flex-row @min-[34rem]/map:flex-wrap @min-[34rem]/map:items-baseline @min-[34rem]/map:justify-end @min-[34rem]/map:gap-x-1.5">
                  <span class="max-w-full truncate {live ? 'text-sm leading-snug font-semibold @min-[34rem]/map:text-lg' : 'font-medium'} {muted ? '' : 'text-foreground'}">{shortSourceLabel[source.name]()}</span>
                  <span class="{network ? 'hidden @min-[34rem]/map:inline' : ''} {look(source) === 'warn' ? 'text-warn' : ''}">{chip.label()}</span>
                </span>
                {#if network}<span class="block truncate @min-[34rem]/map:hidden">{network}</span>{/if}
                {#if source.detail}<span class="hidden truncate @min-[34rem]/map:block">{source.detail}</span>{/if}
                {#if live && raw?.signal_dbm != null}
                  <span class="hidden truncate @min-[42rem]/map:block">{[raw.band && bandLabel(raw.band), m.clients_signal({ signal: raw.signal_dbm })].filter(Boolean).join(' · ')}</span>
                {/if}
                {#if source.rate}
                  <span class="hidden tabular-nums @min-[34rem]/map:block {live ? 'font-semibold text-foreground @min-[42rem]/map:text-base' : ''} {dim(ratesStale && !sourcesStale)}" data-rate>
                    <span class="inline-block whitespace-nowrap">↓ {formatBitRate(source.rate.rxBitsPerSecond)}</span> <span class="inline-block whitespace-nowrap">↑ {formatBitRate(source.rate.txBitsPerSecond)}</span>
                  </span>
                {/if}
              </span>
              {#snippet details()}
                <div class="mb-2 flex items-center justify-between gap-2">
                  <span class="font-semibold">{sourceLabel[source.name]()}</span>
                  <Status kind={chip.kind}>{chip.label()}</Status>
                </div>
                {@render facts(uplinkFacts(source, raw))}
                {@render staleMark(sourcesStale || (ratesStale && source.rate !== null))}
              {/snippet}
            </MapDetails>
          </li>
        {/each}
      </ul>

      <div
        data-part="router"
        class="absolute top-1/2 left-1/2 flex w-[44cqw] -translate-x-1/2 -translate-y-[40px] flex-col items-center gap-1 text-center @min-[34rem]/map:w-56"
      >
        <MapDetails href={href('/system')} label={model.router?.hostname ?? m.topology_router()} class="relative flex size-[80px] items-center justify-center rounded-2xl border border-border bg-muted">
          <RouterIcon aria-hidden="true" size={40} class="text-foreground/80 {dim(routerStale)}" />
          <span class="absolute -top-1 -right-1 size-3 rounded-full ring-2 ring-card topology-dot-{routerDot}" aria-hidden="true"></span>
          {#snippet details()}
            <div class="mb-2 font-semibold">{model.router?.hostname ?? m.topology_router()}</div>
            {#if resources}
              {@render facts([
                [m.system_model(), resources.model],
                [m.system_openwrt(), resources.openwrt],
                [m.system_uptime(), formatUptime(resources.uptime_seconds)],
                [m.system_memory(), m.system_used_of({ used: formatBytes(resources.memory.total_bytes - resources.memory.available_bytes), total: formatBytes(resources.memory.total_bytes) })],
              ])}
            {:else}
              <p class="text-muted-foreground">{m.topology_state_unknown()}</p>
            {/if}
          {/snippet}
        </MapDetails>
        <div class="mt-1 w-full {dim(routerStale)}">
          <div class="line-clamp-2 text-base font-semibold wrap-anywhere">{model.router?.hostname ?? m.topology_router()}</div>
          {#if model.router}<div class="hidden text-sm break-words text-muted-foreground @min-[34rem]/map:block">{model.router.model}</div>{/if}
        </div>
        <div class="mt-1 flex flex-col items-center gap-1 @min-[34rem]/map:flex-row {dim(routerStale)}" data-part="router-badges">
          <MapBadge label={m.topology_internet()} state={internetChip[model.internet].label()} kind={internetChip[model.internet].kind} href={href('/internet')} />
          <MapBadge label={m.dashboard_vpn()} state={vpnChip[model.vpn].label()} kind={vpnChip[model.vpn].kind} href={href('/vpn')} />
          {#if model.tailscale !== 'absent'}
            {@const chip = tailscaleChip[model.tailscale]}
            <MapBadge label={m.tailscale_title()} state={chip.label()} kind={chip.kind} href={href('/vpn/tailscale')} />
          {/if}
          {#if ipv6 !== undefined}
            <MapBadge label={m.topology_ipv6()} state={ipv6 ? m.topology_on() : m.topology_off()} kind={ipv6 ? 'ok' : 'neutral'} href={href('/network/lan')} />
          {/if}
        </div>
      </div>

      <div data-part="clients">
        {#each clientRows as row, i (row.key)}
          {@const Icon = row.icon}
          <a
            href={href('/clients')}
            class="absolute right-(--x) translate-x-1/2 -translate-y-1/2 focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none {node} {row.count ? `topology-node-${clientLink(row.count)}` : 'border-border text-muted-foreground'}"
            style="top: {rowY(i, clientRows.length)}%"
          >
            <Icon aria-hidden="true" size={22} class={dim(clientsStale)} />
            <span class="{textRight} text-muted-foreground {dim(clientsStale)}">
              <span class="block font-medium whitespace-nowrap text-foreground tabular-nums">{row.count === undefined ? '–' : row.text(row.count)}</span>
              {#if row.count === undefined}<span class="block">{m.topology_state_unknown()}</span>{/if}
              {#if row.count && lanBlocked}<span class="block text-warn">{m.uplink_row_no_internet()}</span>{/if}
              {#if row.key === 'wifi' && model.clients?.bands.length}{#each model.clients.bands as { band, count } (band)}<span class="hidden @min-[42rem]/map:block">{bandLabel(band)}: {count}</span>{/each}{/if}
            </span>
          </a>
        {/each}
      </div>

      <!-- One mark for the whole map: beside each part it would cover the neighbours. -->
      <div data-part="marks" class="absolute top-0 right-0 flex gap-1">
        {#if model.clients?.partial}<Status kind="warn">{m.topology_clients_incomplete()}</Status>{/if}
        {@render staleMark(sourcesStale || routerStale || clientsStale || (ratesStale && model.sources.some((s) => s.rate !== null)))}
      </div>
    </div>
  </figure>
{/if}
