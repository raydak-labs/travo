import type { RouteId } from '$app/types';

/** A page of the app: the id of its folder under `src/routes`. */
export type Route = RouteId;

/** Every page; the type check below fails when a route folder is missing here. */
export const ROUTE_LIST = [
  '/',
  '/login',
  '/setup',
  '/internet',
  '/internet/usage',
  '/wifi',
  '/vpn',
  '/vpn/wireguard',
  '/vpn/tailscale',
  '/clients',
  '/services',
  '/services/adguard',
  '/services/sqm',
  '/network/lan',
  '/network/port-forwards',
  '/network/ipv6',
  '/network/diagnostics',
  '/system',
  '/system/hardware',
  '/system/logs',
  '/system/firmware',
  '/system/access',
] as const satisfies readonly Route[];

type Unlisted = Exclude<Route, (typeof ROUTE_LIST)[number]>;
const everyRouteListed: [Unlisted] extends [never] ? true : Unlisted = true;
void everyRouteListed;

const KNOWN = new Set<string>(ROUTE_LIST);

// `#/network` has no page of its own: it opens the group's first page. Old paths keep working.
const LEGACY: Record<string, Route> = {
  '/network': '/network/lan',
  '/network/wan': '/internet',
  '/network/dhcp': '/network/lan',
  '/system/leds': '/system/hardware',
  '/system/tokens': '/system/access',
  '/system/updates': '/system/firmware',
  '/system/reset': '/system/firmware',
};

export type NavGroup = 'internet' | 'vpn' | 'services' | 'network' | 'system';

/** Children of each collapsible nav group, in nav order. */
export const NAV_GROUPS: Record<NavGroup, readonly Route[]> = {
  internet: ['/internet/usage'],
  vpn: ['/vpn/wireguard', '/vpn/tailscale'],
  services: ['/services/adguard', '/services/sqm'],
  network: ['/network/lan', '/network/port-forwards', '/network/ipv6', '/network/diagnostics'],
  system: ['/system/hardware', '/system/logs', '/system/firmware', '/system/access'],
};

/** The page a group label opens; a group without one (Network) only expands. */
export const GROUP_OVERVIEW: Record<NavGroup, Route | null> = {
  internet: '/internet',
  vpn: '/vpn',
  services: '/services',
  network: null,
  system: '/system',
};

/** The nav group a route belongs to (its overview or a child), or null for an everyday page. */
export function navGroup(route: Route): NavGroup | null {
  for (const group of Object.keys(NAV_GROUPS) as NavGroup[]) {
    if (GROUP_OVERVIEW[group] === route || NAV_GROUPS[group].includes(route)) return group;
  }
  return null;
}

/**
 * The page a path shows (the `reroute` hook): a legacy path its new page, anything unknown the
 * dashboard. The address bar keeps the path as typed.
 */
export function routeFor(path: string): Route {
  if (path === '') return '/';
  if (KNOWN.has(path)) return path as Route;
  return LEGACY[path] ?? '/';
}

/** The path part of a location hash (`#/wifi?x` → `/wifi`). */
export function hashPath(hash: string): string {
  return hash.replace(/^#/, '').split('?')[0] ?? '';
}

export const CONNECT_QUERY = 'connect';

/** Whether a location hash asks for the Connect to WiFi dialog. */
export function wantsConnect(hash: string): boolean {
  return new URLSearchParams(hash.split('?')[1] ?? '').has(CONNECT_QUERY);
}

/** Auth state as the guard sees it; `session.svelte.ts` owns the transitions. */
export type AuthState = 'unknown' | 'setup_required' | 'anonymous' | 'authenticated';

/**
 * The route to actually show. `unknown` keeps the route: the app shows a loader until bootstrap
 * resolves, so nothing is redirected on a guess.
 */
export function guard(state: AuthState, route: Route): Route {
  switch (state) {
    case 'unknown':
      return route;
    case 'setup_required':
      return '/setup';
    case 'anonymous':
      return route === '/login' ? route : '/login';
    case 'authenticated':
      return route === '/login' || route === '/setup' ? '/' : route;
  }
}

/**
 * The link to a page. Kit's `resolve` gives the same `#/path` in the browser, but renders
 * without the `#` on the server, where the page tests run.
 */
export function href(route: Route): `#${Route}` {
  return `#${route}`;
}
