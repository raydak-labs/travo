import { PersistedState } from 'runed';
import { APIRequestError } from './api/request';
import { NAV_GROUPS, type NavGroup, navGroup, type Route } from './router';

/** Which nav groups are open. Stored per browser; a convenience, never required. */
export type NavState = Record<NavGroup, boolean>;

export const NAV_STATE_KEY = 'nav:v2';
const VERSION = 2;

const COLLAPSED: NavState = {
  internet: false,
  vpn: false,
  services: false,
  network: false,
  system: false,
};

/** Reads the stored value; a missing, malformed or other-version value gives the first-visit state. */
export function parseNavState(raw: string | null): NavState {
  if (raw === null) return { ...COLLAPSED };
  try {
    const value: unknown = JSON.parse(raw);
    if (typeof value !== 'object' || value === null) return { ...COLLAPSED };
    const { version, open } = value as { version?: unknown; open?: unknown };
    if (version !== VERSION || typeof open !== 'object' || open === null) return { ...COLLAPSED };
    const groups = open as Record<string, unknown>;
    return {
      internet: groups.internet === true,
      vpn: groups.vpn === true,
      services: groups.services === true,
      network: groups.network === true,
      system: groups.system === true,
    };
  } catch {
    return { ...COLLAPSED };
  }
}

export function serializeNavState(state: NavState): string {
  return JSON.stringify({ version: VERSION, open: state });
}

/** Opens the group that holds the current route, so its highlighted child is visible. */
export function withRoute(state: NavState, route: Route): NavState {
  const group = navGroup(route);
  return group === null || state[group] ? state : { ...state, [group]: true };
}

/** localStorage can be absent or throw (private mode, blocked site data): then the state lives in memory. */
export type StorageWindow = typeof globalThis & Window;

export function storageWindow(): StorageWindow | undefined {
  try {
    if (typeof window === 'undefined') return undefined;
    window.localStorage.getItem(NAV_STATE_KEY);
    return window;
  } catch {
    return undefined;
  }
}

export function persistedNavState(win: StorageWindow | undefined = storageWindow()) {
  return new PersistedState<NavState>(
    NAV_STATE_KEY,
    { ...COLLAPSED },
    {
      serializer: { serialize: serializeNavState, deserialize: parseNavState },
      window: win,
    },
  );
}

// Services hides only when the daemon cannot supervise AdGuard Home at all (503).
export function isServicesUnavailable(error: unknown): boolean {
  return error instanceof APIRequestError && error.status === 503;
}

// SQM hides only on explicit 503 sqm_not_installed; any other failure keeps it visible (docs/web-ui.md).
export function isSqmAbsent(error: unknown): boolean {
  return (
    error instanceof APIRequestError && error.status === 503 && error.code === 'sqm_not_installed'
  );
}

export function visibleNavChildren(group: NavGroup, sqmAbsent: boolean): readonly Route[] {
  const list = NAV_GROUPS[group];
  if (group === 'services' && sqmAbsent) return list.filter((r) => r !== '/services/sqm');
  return list;
}
