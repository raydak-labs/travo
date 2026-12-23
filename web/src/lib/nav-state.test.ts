import { describe, expect, it, vi } from 'vitest';
import {
  NAV_STATE_KEY,
  parseNavState,
  persistedNavState,
  type StorageWindow,
  serializeNavState,
  storageWindow,
  withRoute,
} from './nav-state';

function windowWith(storage: Partial<Storage>): StorageWindow {
  return { localStorage: storage } as unknown as StorageWindow;
}

function memoryWindow(entries: Record<string, string> = {}) {
  const writes: [string, string][] = [];
  const win = windowWith({
    getItem: (key) => entries[key] ?? null,
    setItem: (key, value) => {
      entries[key] = value;
      writes.push([key, value]);
    },
  });
  return { win, writes };
}

const collapsed = { internet: false, vpn: false, services: false, network: false, system: false };

describe('nav state', () => {
  it('starts collapsed on a first visit', () => {
    expect(parseNavState(null)).toEqual(collapsed);
    expect(persistedNavState(memoryWindow().win).current).toEqual(collapsed);
  });

  it('opens the group of a child route and leaves everyday routes alone', () => {
    expect(withRoute(collapsed, '/network/port-forwards')).toEqual({ ...collapsed, network: true });
    expect(withRoute(collapsed, '/system/access')).toEqual({ ...collapsed, system: true });
    expect(withRoute(collapsed, '/vpn/tailscale')).toEqual({ ...collapsed, vpn: true });
    expect(withRoute(collapsed, '/services')).toEqual({ ...collapsed, services: true });
    expect(withRoute(collapsed, '/internet/usage')).toEqual({ ...collapsed, internet: true });
    expect(withRoute(collapsed, '/wifi')).toBe(collapsed);
  });

  it('returns the same state when the group is already open', () => {
    const open = { ...collapsed, network: true };
    expect(withRoute(open, '/network/lan')).toBe(open);
  });

  it('restores the stored state', () => {
    const stored = serializeNavState({ ...collapsed, vpn: true, system: true });
    expect(persistedNavState(memoryWindow({ [NAV_STATE_KEY]: stored }).win).current).toEqual({
      ...collapsed,
      vpn: true,
      system: true,
    });
  });

  it.each([
    ['not json', '{'],
    ['other version', JSON.stringify({ version: 1, open: { network: true, system: true } })],
    ['no version', JSON.stringify({ open: { network: true } })],
    ['wrong shape', JSON.stringify({ version: 2, open: 'network' })],
    ['array', '[1]'],
    ['null', 'null'],
  ])('ignores a %s value', (_name, raw) => {
    expect(parseNavState(raw)).toEqual(collapsed);
  });

  it('treats non-boolean group values as closed', () => {
    expect(
      parseNavState(JSON.stringify({ version: 2, open: { network: 'yes', system: true } })),
    ).toEqual({ ...collapsed, system: true });
  });

  it('survives storage that is unavailable or whose writes throw', () => {
    const broken = windowWith({
      getItem: () => null,
      setItem: () => {
        throw new Error('blocked');
      },
    });
    vi.spyOn(console, 'error').mockImplementation(() => {});
    for (const state of [persistedNavState(broken), persistedNavState(undefined)]) {
      expect(state.current).toEqual(collapsed);
      expect(() => {
        state.current = { ...collapsed, vpn: true };
      }).not.toThrow();
    }
  });

  it('treats storage whose reads throw as unavailable', () => {
    vi.stubGlobal('window', {
      localStorage: {
        getItem: () => {
          throw new Error('blocked');
        },
      },
    });
    try {
      expect(storageWindow()).toBeUndefined();
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it('writes under the versioned key', () => {
    const { win, writes } = memoryWindow();
    const state = persistedNavState(win);
    state.current = { ...collapsed, network: true };
    expect(writes.at(-1)).toEqual([
      'nav:v2',
      '{"version":2,"open":{"internet":false,"vpn":false,"services":false,"network":true,"system":false}}',
    ]);
  });
});
