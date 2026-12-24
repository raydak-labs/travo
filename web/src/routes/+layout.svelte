<script lang="ts">
import ChevronRight from '@lucide/svelte/icons/chevron-right';
import Globe from '@lucide/svelte/icons/globe';
import LayoutDashboard from '@lucide/svelte/icons/layout-dashboard';
import Menu from '@lucide/svelte/icons/menu';
import MoonStar from '@lucide/svelte/icons/moon-star';
import Network from '@lucide/svelte/icons/network';
import Server from '@lucide/svelte/icons/server';
import Settings from '@lucide/svelte/icons/settings';
import Shield from '@lucide/svelte/icons/shield';
import Sun from '@lucide/svelte/icons/sun';
import Users from '@lucide/svelte/icons/users';
import Wifi from '@lucide/svelte/icons/wifi';
import { type Snippet, untrack } from 'svelte';
import { MediaQuery } from 'svelte/reactivity';
import Button from '#lib/components/ui/button/button.svelte';
import * as Collapsible from '#lib/components/ui/collapsible';
import { Toaster } from '#lib/components/ui/sonner';
import { afterNavigate, goto } from '$app/navigation';
import { page } from '$app/state';
import '../app.css';
import '#lib/api/client';
import { fetchAdGuard } from '#lib/api/adguard';
import { getGetAdGuardQueryKey, getGetSqmQueryKey } from '#lib/api/gen';
import { fetchSQM } from '#lib/api/sqm';
import { ownDashboardEvents, restoreDashboardEvents } from '#lib/app-dashboard-events';
import logo from '#lib/assets/logo.webp';
import { dashboardEvents } from '#lib/dashboard-events.svelte';
import {
  isServicesUnavailable,
  isSqmAbsent,
  persistedNavState,
  visibleNavChildren,
  withRoute,
} from '#lib/nav-state';
import { m } from '#lib/paraglide/messages.js';
import { apiQuery } from '#lib/query';
import { GROUP_OVERVIEW, guard, href, type NavGroup, navGroup, type Route } from '#lib/router';
import { session } from '#lib/session.svelte';
import { theme } from '#lib/theme.svelte';
import AlertBanner from '#lib/ui/AlertBanner.svelte';
import LazyHost from '#lib/ui/LazyHost.svelte';
import LoadState from '#lib/ui/LoadState.svelte';
import { lazyComponent } from '#lib/ui/lazy';
import type { LoadStatus } from '#lib/ui/load-status';
import { enter } from '#lib/ui/motion';
import TimezoneMismatchBanner from '#lib/ui/TimezoneMismatchBanner.svelte';

let { children }: { children: Snippet } = $props();

let drawerOpen = $state(false);
let navChunk = $state<LoadStatus>({ state: 'loading' });
let menuButton: HTMLElement | null = $state(null);
const mobileNav = lazyComponent(() => import('#lib/ui/MobileNav.svelte'));
const headerMenu = lazyComponent(() => import('#lib/ui/HeaderMenu.svelte'));
// Below 900px, the narrowest window where the network map fits beside the sidebar, mount the modal
// navigation only while open.
const mobile = new MediaQuery('max-width: 899.98px', false);
$effect(() => {
  if (!mobile.current) drawerOpen = false;
});

function openDrawer() {
  navChunk = { state: 'loading' };
  drawerOpen = true;
}

function closeDrawer() {
  if (!drawerOpen) return;
  drawerOpen = false;
  queueMicrotask(() => menuButton?.focus());
}

function onNavStatus(status: LoadStatus) {
  navChunk = status;
}

// Escape dismisses until the sheet chunk loads. A failed chunk has no sheet, so the shell draws Close.
function onDrawerKey(event: KeyboardEvent) {
  if (!drawerOpen || navChunk.state === 'ready' || event.key !== 'Escape') return;
  event.preventDefault();
  closeDrawer();
}

// Everyday pages first; Internet, VPN and Services open an overview, Network and System hold the expert pages.
type NavItem = { route: Route; label: () => string; icon: typeof Wifi };
type NavGroupItem = { group: NavGroup; label: () => string; icon: typeof Wifi };
const entries: (NavItem | NavGroupItem)[] = [
  { route: '/', label: () => m.nav_dashboard(), icon: LayoutDashboard },
  { group: 'internet', label: () => m.nav_internet(), icon: Globe },
  { route: '/wifi', label: () => m.nav_wifi(), icon: Wifi },
  { group: 'vpn', label: () => m.nav_vpn(), icon: Shield },
  { route: '/clients', label: () => m.nav_clients(), icon: Users },
  { group: 'services', label: () => m.nav_services(), icon: Server },
  { group: 'network', label: () => m.nav_group_network(), icon: Network },
  { group: 'system', label: () => m.nav_group_system(), icon: Settings },
];
const childLabels: Partial<Record<Route, () => string>> = {
  '/internet/usage': () => m.usage_title(),
  '/vpn/wireguard': () => m.nav_vpn_wireguard(),
  '/vpn/tailscale': () => m.nav_vpn_tailscale(),
  '/services/adguard': () => m.nav_services_adguard(),
  '/services/sqm': () => m.nav_services_sqm(),
  '/network/lan': () => m.nav_network_lan(),
  '/network/port-forwards': () => m.nav_network_port_forwards(),
  '/network/diagnostics': () => m.nav_network_diagnostics(),
  '/system/hardware': () => m.nav_system_hardware(),
  '/system/logs': () => m.nav_system_logs(),
  '/system/firmware': () => m.nav_system_firmware(),
  '/system/access': () => m.nav_system_access(),
};

// Open groups survive reloads (nav:v2); the group holding the current page always opens.
// Only a toggle is stored; a group opened for the current route stays open in memory.
const storedNav = persistedNavState();
let navState = $state(storedNav.current);
$effect(() => {
  const route = shown;
  untrack(() => {
    navState = withRoute(navState, route);
  });
});
function setGroup(group: NavGroup, open: boolean) {
  navState = { ...navState, [group]: open };
  storedNav.current = navState;
}

const authenticated = $derived(session.state === 'authenticated');

const adguardNav = apiQuery(
  () => getGetAdGuardQueryKey(),
  fetchAdGuard,
  undefined,
  () => authenticated,
);
const sqmNav = apiQuery(
  () => getGetSqmQueryKey(),
  fetchSQM,
  undefined,
  () => authenticated,
);
const servicesUnavailable = $derived(adguardNav.isError && isServicesUnavailable(adguardNav.error));
const sqmAbsent = $derived(sqmNav.isError && isSqmAbsent(sqmNav.error));
const shownNav = $derived(
  entries.filter((item) => !('group' in item && item.group === 'services' && servicesUnavailable)),
);
function visibleChildren(group: NavGroup): readonly Route[] {
  return visibleNavChildren(group, sqmAbsent);
}

void session.bootstrap();

function navigate(route: Route, { replace = false } = {}): Promise<void> {
  return goto(href(route), { replace });
}

async function logout() {
  dashboardEvents.clear();
  // Leave the page first so the guard does not remember it as the place to return to.
  await navigate('/');
  void session.logout();
}

// The shell, not a page, owns the stream. Navigation does not restart it; login,
// expiry and a replacement session after password change each key a new owner.
$effect(() => ownDashboardEvents(authenticated, session.generation, dashboardEvents));
// The `reroute` hook maps every path to a page, so the id is only null before the first navigation.
const requested = $derived<Route>(page.route.id ?? '/');
// What is shown: the requested route after the guard. While the state is unknown nothing is shown
// but the loader (or the bootstrap error), so a reload never flashes the wrong page.
const shown = $derived(guard(session.state, requested));
const bootstrapStatus = $derived(
  session.error === null
    ? ({ state: 'loading' } as const)
    : ({ state: 'error', message: session.error } as const),
);

// Apply the guard to the address bar too, and remember where an expired or anonymous user was going.
// Leaving login/setup after authenticating goes to returnTo here, in one step, so the dashboard
// never mounts in between.
$effect(() => {
  const wanted = requested;
  if (shown === wanted) return;
  if (shown === '/login') session.returnTo = wanted === '/setup' ? null : wanted;
  if (session.state === 'authenticated' && (wanted === '/login' || wanted === '/setup')) {
    const next = session.returnTo ?? '/';
    session.returnTo = null;
    void navigate(next, { replace: true });
    return;
  }
  void navigate(shown, { replace: true });
});

let content = $state<HTMLElement>();
afterNavigate(({ from }) => {
  drawerOpen = false;
  if (from) enter(content);
});
</script>

<svelte:window
  onkeydown={onDrawerKey}
  onpagehide={() => dashboardEvents.stop()}
  onpageshow={(e) =>
    restoreDashboardEvents(e.persisted, authenticated, session.generation, dashboardEvents)}
/>

{#snippet navLink(route: Route, label: string, Icon?: typeof Wifi)}
  <Button variant="ghost"
    href={href(route)}
    aria-current={shown === route ? 'page' : undefined}
    class="w-full justify-start gap-3 font-normal text-muted-foreground aria-[current=page]:bg-muted aria-[current=page]:font-medium aria-[current=page]:text-foreground"
    >{#if Icon}<Icon aria-hidden="true" size={18} />{/if}{label}</Button
  >
{/snippet}

{#snippet shellActions()}
      <div class="flex items-center gap-1">
        <Button variant="ghost" size="icon"
          type="button"
          class={authenticated && mobile.current ? 'hidden' : ''}
          aria-label={m.theme_toggle()}
          onclick={() => theme.toggle()}
        >
          {#if theme.value === 'dark'}
            <Sun aria-hidden="true" size={20} />
          {:else}
            <MoonStar aria-hidden="true" size={20} />
          {/if}
        </Button>
        {#if authenticated}
          <LazyHost
            load={headerMenu}
            props={{ version: dashboardEvents.resources.data?.app.version, mobile: mobile.current, logout }}
          />
        {/if}
      </div>
{/snippet}

{#snippet navigation()}
    <nav aria-label={m.nav_label()} class="flex-1 overflow-y-auto px-2 pb-4">
      <ul class="flex flex-col gap-1">
        {#each shownNav as item ('group' in item ? item.group : item.route)}
          {#if 'route' in item}
            <li>{@render navLink(item.route, item.label(), item.icon)}</li>
          {:else}
            {@const Icon = item.icon}
            {@const overview = GROUP_OVERVIEW[item.group]}
            {@const children = visibleChildren(item.group)}
            {@const inside = navGroup(shown) === item.group}
            <li>
              <Collapsible.Root open={navState[item.group]} onOpenChange={(open) => setGroup(item.group, open)}>
                <div class="flex items-center gap-1">
                  {#if overview}
                    <Button variant="ghost"
                      href={href(overview)}
                      aria-current={shown === overview ? 'page' : undefined}
                      class="min-w-0 flex-1 justify-start gap-3 font-normal aria-[current=page]:bg-muted aria-[current=page]:font-medium aria-[current=page]:text-foreground {inside ? 'text-foreground' : 'text-muted-foreground'}"
                      ><Icon aria-hidden="true" size={18} />{item.label()}</Button
                    >
                  {:else}
                    <Button variant="ghost" type="button"
                      aria-expanded={navState[item.group]}
                      onclick={() => setGroup(item.group, !navState[item.group])}
                      class="min-w-0 flex-1 justify-start gap-3 font-normal aria-expanded:bg-transparent {inside ? 'text-foreground' : 'text-muted-foreground'}"
                      ><Icon aria-hidden="true" size={18} />{item.label()}</Button
                    >
                  {/if}
                  <Collapsible.Trigger>
                    {#snippet child({ props })}
                      <Button {...props} variant="ghost" size="icon" type="button"
                        aria-label={m.nav_group_toggle({ group: item.label() })}
                        class="size-8 shrink-0 aria-expanded:bg-transparent [&[data-state=open]>svg]:rotate-90"
                        ><ChevronRight aria-hidden="true" size={16} class="transition-transform" /></Button
                      >
                    {/snippet}
                  </Collapsible.Trigger>
                </div>
                <Collapsible.Content>
                  <ul class="mt-1 ml-[1.2rem] flex flex-col gap-1 border-l border-border pl-3">
                    {#each children as route (route)}
                      <li>{@render navLink(route, childLabels[route]?.() ?? route)}</li>
                    {/each}
                  </ul>
                </Collapsible.Content>
              </Collapsible.Root>
            </li>
          {/if}
        {/each}
      </ul>
    </nav>
{/snippet}

<div class="flex h-full w-full overflow-hidden">
  {#if authenticated}
    {#if mobile.current}
      {#if drawerOpen}
        {#if navChunk.state === 'error'}
          <button
            type="button"
            class="fixed inset-0 z-40 bg-black/50"
            aria-label={m.nav_close()}
            onclick={closeDrawer}
          ></button>
        {/if}
        <div
          class={navChunk.state === 'error'
            ? 'fixed inset-y-0 left-0 z-50 flex w-60 flex-col gap-3 overflow-y-auto border-r border-border bg-surface p-3'
            : 'contents'}
        >
          {#if navChunk.state === 'error'}
            <Button variant="outline" type="button" onclick={closeDrawer}>{m.nav_close()}</Button>
          {/if}
          <LazyHost
            load={mobileNav}
            onStatus={onNavStatus}
            props={{ children: navigation, close: closeDrawer, returnFocus: menuButton }}
          />
        </div>
      {/if}
    {:else}
      <aside id="sidebar" class="flex w-60 shrink-0 flex-col border-r border-border">
        <header class="flex items-center gap-2 py-3 pr-2 pl-4 font-semibold">
          <img src={logo} alt="" class="size-6" /><span class="mr-auto">{m.app_name()}</span>
          {@render shellActions()}
        </header>
        {@render navigation()}
      </aside>
    {/if}
  {/if}

  <div class="flex min-w-0 flex-1 flex-col">
    <!-- Desktop keeps these in the sidebar; the content starts at the top. -->
    {#if mobile.current || !authenticated}
    <header class="flex items-center justify-between border-b border-border px-4 py-2">
      <Button variant="ghost" size="icon"
        type="button"
        class="min-[900px]:invisible {authenticated ? '' : 'invisible'}"
        aria-label={m.nav_open()}
        aria-controls="sidebar"
        aria-expanded={drawerOpen}
        bind:ref={menuButton}
        onclick={openDrawer}
      >
        <Menu aria-hidden="true" size={20} />
      </Button>
      {#if authenticated && mobile.current}
        <span class="mr-auto flex items-center gap-2 pl-1 font-semibold"><img src={logo} alt="" class="size-6" />{m.app_name()}</span>
      {/if}
      {@render shellActions()}
    </header>
    {/if}

    <main class="flex-1 overflow-y-auto p-4 md:px-8 md:py-10">
      <div bind:this={content} class="@container/page mx-auto max-w-[88rem]">
        {#if authenticated}
          <AlertBanner list={dashboardEvents.alerts.data} />
          <TimezoneMismatchBanner generation={session.generation} />
        {/if}
        {#if session.state === 'unknown'}
          <LoadState status={bootstrapStatus} retry={() => session.bootstrap()}>
            <span></span>
          </LoadState>
        {:else if shown === requested}
          {@render children()}
        {:else}
          <LoadState status={{ state: 'loading' }} retry={() => {}}><span></span></LoadState>
        {/if}
      </div>
    </main>
  </div>
</div>

<!-- The shell owns the one toast region; pages call notify / transactionToast (docs/web-ui.md). -->
<Toaster theme={theme.value} containerAriaLabel={m.notifications()} />
