import { describe, expect, it, vi } from 'vitest';

describe('loadUPlot', () => {
  it('does not cache a failed import, then loads uPlot once and shares it', async () => {
    const UPlot = class {};
    let fail = true;
    const factory = vi.fn(() => {
      if (fail) throw new Error('chunk 404');
      return { default: UPlot };
    });
    vi.doMock('uplot', factory);
    const { loadUPlot } = await import('./uplot-loader');
    await expect(loadUPlot()).rejects.toThrow();
    fail = false;
    expect(await loadUPlot()).toBe(UPlot);
    expect(await loadUPlot()).toBe(UPlot);
    expect(factory).toHaveBeenCalledTimes(2);
  });
});
