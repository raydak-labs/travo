import { afterEach, describe, expect, it, vi } from 'vitest';

describe('theme', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.resetModules();
  });

  it('toggles even when storage is blocked', async () => {
    let attribute = 'dark';
    vi.stubGlobal('document', {
      documentElement: {
        getAttribute: () => attribute,
        setAttribute: (_: string, value: string) => {
          attribute = value;
        },
      },
    });
    vi.stubGlobal('window', {
      get localStorage(): Storage {
        throw new Error('blocked');
      },
    });
    const { theme } = await import('./theme.svelte');
    theme.toggle();
    expect(theme.value).toBe('light');
    expect(attribute).toBe('light');
  });
});
