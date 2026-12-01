import type { Component } from 'svelte';

export type LazyComponent = Component<Record<string, unknown>>;
export type ComponentImport = () => Promise<LazyComponent>;

/**
 * Wraps a dynamic import so each chunk is requested once. A rejected import is not cached, so a
 * retry after a network failure fetches the chunk again.
 */
export function lazyComponent(importer: () => Promise<{ default: unknown }>): ComponentImport {
  let cached: Promise<LazyComponent> | undefined;
  return () => {
    cached ??= importer().then(
      (module) => module.default as LazyComponent,
      (error) => {
        cached = undefined;
        throw error;
      },
    );
    return cached;
  };
}
