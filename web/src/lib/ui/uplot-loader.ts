import type uPlot from 'uplot';

let cached: Promise<typeof uPlot> | undefined;

/**
 * Loads uPlot on first use, as its own chunk shared by the pages with charts (ADR 0038). A
 * rejected import is not cached, so a retry after a network failure fetches the chunk again.
 */
export function loadUPlot(): Promise<typeof uPlot> {
  cached ??= import('uplot').then(
    (module) => module.default,
    (error) => {
      cached = undefined;
      throw error;
    },
  );
  return cached;
}
