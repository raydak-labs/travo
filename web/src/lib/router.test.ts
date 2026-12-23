import { describe, expect, it } from 'vitest';
import {
  type AuthState,
  GROUP_OVERVIEW,
  guard,
  hashPath,
  href,
  NAV_GROUPS,
  type NavGroup,
  navGroup,
  ROUTE_LIST,
  type Route,
  routeFor,
  wantsConnect,
} from './router';

const route = (hash: string) => routeFor(hashPath(hash));

describe('router', () => {
  it.each(ROUTE_LIST.map((r) => [`#${r}`, r] as const))('shows %j as %s', (hash, r) => {
    expect(route(hash)).toBe(r);
  });

  it.each(ROUTE_LIST)('links %s by its hash', (r) => {
    expect(href(r)).toBe(`#${r}`);
    expect(route(href(r))).toBe(r);
  });

  it('ignores the query and treats an empty hash as the dashboard', () => {
    expect(route('')).toBe('/');
    expect(route('#')).toBe('/');
    expect(route('#/system?tab=x')).toBe('/system');
  });

  it('opens LAN for the Network group path', () => {
    expect(route('#/network')).toBe('/network/lan');
  });

  it('falls back to the dashboard for unknown hashes', () => {
    expect(route('#/nope')).toBe('/');
    expect(route('#/system/extra')).toBe('/');
    expect(route('#/network/nope')).toBe('/');
  });

  it('keeps old paths working', () => {
    expect(route('#/system/leds')).toBe('/system/hardware');
    expect(route('#/system/tokens')).toBe('/system/access');
    expect(route('#/system/updates')).toBe('/system/firmware');
    expect(route('#/system/reset')).toBe('/system/firmware');
    expect(route('#/network/wan')).toBe('/internet');
    expect(route('#/network/dhcp')).toBe('/network/lan');
    expect(route('#/network/ipv6')).toBe('/network/lan');
  });

  it.each(
    (Object.keys(NAV_GROUPS) as NavGroup[]).flatMap((group) =>
      NAV_GROUPS[group].map((r) => [r, group] as const),
    ),
  )('puts %s in the %s group', (r, group) => {
    expect(navGroup(r)).toBe(group);
  });

  it('puts each overview in its group and has none for Network', () => {
    expect(navGroup('/internet')).toBe('internet');
    expect(navGroup('/vpn')).toBe('vpn');
    expect(navGroup('/services')).toBe('services');
    expect(navGroup('/system')).toBe('system');
    expect(GROUP_OVERVIEW.network).toBeNull();
  });

  it('keeps everyday pages out of the groups', () => {
    for (const r of ['/', '/wifi', '/clients'] as const) {
      expect(navGroup(r)).toBeNull();
    }
  });
});

describe('guard', () => {
  const want = (state: AuthState, r: Route): Route => {
    if (state === 'unknown') return r;
    if (state === 'setup_required') return '/setup';
    if (state === 'anonymous') return '/login';
    return r === '/login' || r === '/setup' ? '/' : r;
  };
  const states: AuthState[] = ['unknown', 'setup_required', 'anonymous', 'authenticated'];
  const cases = states.flatMap((state) =>
    ROUTE_LIST.map((r) => [state, r, want(state, r)] as const),
  );

  it.each(cases)('%s + %s -> %s', (state, r, expected) => {
    expect(guard(state, r)).toBe(expected);
  });

  it('pins the redirects that matter', () => {
    expect(guard('anonymous', '/login')).toBe('/login');
    expect(guard('anonymous', '/system/firmware')).toBe('/login');
    expect(guard('authenticated', '/setup')).toBe('/');
    expect(guard('setup_required', '/network/lan')).toBe('/setup');
  });
});

describe('connect dialog flag', () => {
  it('reads the flag from the hash query', () => {
    expect(route('#/internet?connect')).toBe('/internet');
    expect(wantsConnect('#/internet?connect')).toBe(true);
    expect(wantsConnect('#/internet')).toBe(false);
  });
});
