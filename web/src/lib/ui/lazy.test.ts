import { describe, expect, it, vi } from 'vitest';
import { lazyComponent } from './lazy';

describe('lazyComponent', () => {
  it('imports the chunk once and shares the result', async () => {
    const Loaded = {};
    const importer = vi.fn().mockResolvedValue({ default: Loaded });
    const load = lazyComponent(importer);
    expect(await load()).toBe(Loaded);
    expect(await load()).toBe(Loaded);
    expect(importer).toHaveBeenCalledTimes(1);
  });

  it('does not cache a failed import, so retry fetches the chunk again', async () => {
    const Loaded = {};
    const importer = vi
      .fn()
      .mockRejectedValueOnce(new Error('chunk 404'))
      .mockResolvedValueOnce({ default: Loaded });
    const load = lazyComponent(importer);
    await expect(load()).rejects.toThrow('chunk 404');
    expect(await load()).toBe(Loaded);
    expect(importer).toHaveBeenCalledTimes(2);
  });
});
