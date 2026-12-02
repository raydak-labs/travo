import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

// query-core never polls on the server, and it decides that from `window` when it loads.
vi.hoisted(() => {
  Object.assign(globalThis, { window: globalThis });
});

import { onlineManager, QueryObserver } from '@tanstack/svelte-query';
import { apiQueryOptions, loadView, queryClient } from './query';
import { resetQueries, seedQuery } from './query.test-helper';

// The Svelte wrapper needs a client-side component; the observer runs the same options.
function mount<T>(fetch: (signal: AbortSignal) => Promise<T>, interval?: number) {
  const observer = new QueryObserver(queryClient, apiQueryOptions(['test'], fetch, interval));
  const destroy = observer.subscribe(() => {});
  const query = {
    get data() {
      return observer.getCurrentResult().data;
    },
    get view() {
      const result = observer.getCurrentResult();
      return loadView({ ...result, refetch: () => observer.refetch() });
    },
  };
  return { query, destroy };
}

function hang(signal: AbortSignal): Promise<string> {
  return new Promise((_, reject) => signal.addEventListener('abort', () => reject(signal.reason)));
}

describe('apiQuery', () => {
  beforeEach(() => {
    resetQueries();
    vi.useFakeTimers();
  });
  afterEach(() => vi.useRealTimers());

  it('turns a rejection into an error state and recovers on retry', async () => {
    const fn = vi.fn().mockRejectedValueOnce(new Error('down')).mockResolvedValueOnce('up');
    const { query, destroy } = mount(fn);
    expect(query.view.status).toEqual({ state: 'loading' });
    await vi.advanceTimersByTimeAsync(0);
    expect(query.view.status).toEqual({ state: 'error', message: 'down' });
    query.view.retry();
    expect(query.view.status).toEqual({ state: 'loading' });
    await vi.advanceTimersByTimeAsync(0);
    expect(query.view).toMatchObject({ status: { state: 'ready' }, stale: true });
    expect(query.data).toBe('up');
    destroy();
  });

  it('keeps the value ready while a poll is in flight, then shows the new one', async () => {
    let resolvePoll: (value: string) => void = () => {};
    const fn = vi
      .fn()
      .mockResolvedValueOnce('initial')
      .mockImplementationOnce(() => new Promise<string>((resolve) => (resolvePoll = resolve)));
    const { query, destroy } = mount(fn, 10_000);
    await vi.advanceTimersByTimeAsync(0);
    expect(query.data).toBe('initial');
    await vi.advanceTimersByTimeAsync(10_000);
    expect(fn).toHaveBeenCalledTimes(2);
    expect(query.view.status).toEqual({ state: 'ready' });
    expect(query.data).toBe('initial');
    resolvePoll('refreshed');
    await vi.advanceTimersByTimeAsync(0);
    expect(query.data).toBe('refreshed');
    destroy();
  });

  it('polls at the interval until unmounted', async () => {
    const fn = vi.fn().mockResolvedValue('up');
    const { destroy } = mount(fn, 10_000);
    await vi.advanceTimersByTimeAsync(0);
    expect(fn).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(10_000);
    expect(fn).toHaveBeenCalledTimes(2);
    destroy();
    await vi.advanceTimersByTimeAsync(20_000);
    expect(fn).toHaveBeenCalledTimes(2);
  });

  it('lets a slow poll finish instead of starting an overlapping one', async () => {
    let resolveSlow: (value: string) => void = () => {};
    const fn = vi
      .fn()
      .mockImplementationOnce(() => new Promise<string>((resolve) => (resolveSlow = resolve)));
    const { query, destroy } = mount(fn, 10_000);
    await vi.advanceTimersByTimeAsync(15_000);
    expect(fn).toHaveBeenCalledTimes(1);
    resolveSlow('slow but successful');
    await vi.advanceTimersByTimeAsync(0);
    expect(query.data).toBe('slow but successful');
    destroy();
  });

  it('aborts a poll after two intervals and recovers on a later one', async () => {
    const fn = vi.fn().mockImplementationOnce(hang).mockResolvedValueOnce('recovered');
    const { query, destroy } = mount(fn, 10_000);
    await vi.advanceTimersByTimeAsync(19_999);
    expect(fn.mock.calls[0]?.[0].aborted).toBe(false);
    await vi.advanceTimersByTimeAsync(1);
    expect(fn.mock.calls[0]?.[0].aborted).toBe(true);
    await vi.advanceTimersByTimeAsync(10_000);
    expect(query.data).toBe('recovered');
    expect(query.view.status).toEqual({ state: 'ready' });
    destroy();
  });

  it('aborts a one-off read after five seconds', async () => {
    const fn = vi.fn().mockImplementation(hang);
    const { query, destroy } = mount(fn);
    await vi.advanceTimersByTimeAsync(5_000);
    expect(query.view.status).toEqual({ state: 'error', message: 'The request timed out' });
    destroy();
  });

  it('accepts an absent value as a successful read', async () => {
    const { query, destroy } = mount(() => Promise.resolve(null));
    await vi.advanceTimersByTimeAsync(0);
    expect(query.view.status).toEqual({ state: 'ready' });
    expect(query.data).toBeNull();
    destroy();
  });

  it('leaves no timeout behind once a read settles', async () => {
    const { destroy } = mount(() => Promise.resolve('up'));
    await vi.advanceTimersByTimeAsync(0);
    expect(vi.getTimerCount()).toBe(0);
    destroy();
  });

  it('hands out a new value after each reload, even when equal', async () => {
    const { query, destroy } = mount(() => Promise.resolve({ proto: 'dhcp' }), 10_000);
    await vi.advanceTimersByTimeAsync(0);
    const first = query.data;
    await vi.advanceTimersByTimeAsync(10_000);
    expect(query.data).toEqual(first);
    expect(query.data).not.toBe(first);
    destroy();
  });

  it('reads even when the browser reports offline: the router is on the LAN', async () => {
    onlineManager.setOnline(false);
    try {
      const { query, destroy } = mount(() => Promise.resolve('up'));
      await vi.advanceTimersByTimeAsync(0);
      expect(query.data).toBe('up');
      destroy();
    } finally {
      onlineManager.setOnline(true);
    }
  });

  it('does not read while disabled', async () => {
    const fn = vi.fn().mockResolvedValue('up');
    const observer = new QueryObserver(queryClient, apiQueryOptions(['test'], fn, 1_000, false));
    const destroy = observer.subscribe(() => {});
    await vi.advanceTimersByTimeAsync(5_000);
    expect(fn).not.toHaveBeenCalled();
    destroy();
  });

  it('forgets seeded defaults on reset, so later reads are not kept fresh forever', () => {
    seedQuery(['test'], 'seeded');
    resetQueries();
    expect(queryClient.getQueryDefaults(['test']).staleTime).toBeUndefined();
  });
});
