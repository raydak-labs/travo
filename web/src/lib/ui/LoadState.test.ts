import { createRawSnippet } from 'svelte';
import { render } from 'svelte/server';
import { describe, expect, it } from 'vitest';
import LoadState from './LoadState.svelte';
import type { LoadStatus } from './load-status';

const content = createRawSnippet(() => ({ render: () => '<p>CONTENT</p>' }));

function html(status: LoadStatus, stale = false): string {
  return render(LoadState, { props: { status, retry: () => {}, stale, children: content } }).body;
}

describe('LoadState', () => {
  it('renders a skeleton while loading, not content', () => {
    const out = html({ state: 'loading' });
    expect(out).toContain('skeleton');
    expect(out).not.toContain('CONTENT');
  });

  it('renders the error and a retry button on failure, never content or nothing', () => {
    const out = html({ state: 'error', message: 'boom' });
    expect(out).toContain('role="alert"');
    expect(out).toContain('boom');
    expect(out).toContain('<button');
    expect(out).not.toContain('CONTENT');
    // A plain row inside the surrounding card, not a second bordered Alert box.
    expect(out).not.toContain('data-slot="alert"');
  });

  it('keeps the known value, dimmed, beside the error when stale', () => {
    const out = html({ state: 'error', message: 'boom' }, true);
    expect(out).toContain('CONTENT');
    expect(out).toContain('opacity-60');
    expect(out).toContain('boom');
    expect(out).toContain('Last known value');
    expect(out).toContain('<button');
  });

  it('keeps the known value, dimmed, while a retry loads', () => {
    const out = html({ state: 'loading' }, true);
    expect(out).toContain('CONTENT');
    expect(out).toContain('opacity-60');
    expect(out).not.toContain('skeleton');
  });

  it('renders only the error when not stale', () => {
    const out = html({ state: 'error', message: 'boom' }, false);
    expect(out).not.toContain('CONTENT');
    expect(out).not.toContain('Last known value');
  });

  it('renders content when ready', () => {
    expect(html({ state: 'ready' })).toContain('CONTENT');
  });
});
