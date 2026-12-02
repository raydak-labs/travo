import { render } from 'svelte/server';
import { describe, expect, it } from 'vitest';
import Spinner from '#lib/components/ui/spinner/spinner.svelte';

describe('Spinner', () => {
  it('announces loading by default', () => {
    const { body } = render(Spinner);
    expect(body).toContain('role="status"');
    expect(body).toContain('aria-label="Loading"');
  });

  it('carries no role or label when hidden from assistive tech', () => {
    const { body } = render(Spinner, { props: { 'aria-hidden': 'true' } });
    expect(body).toContain('aria-hidden="true"');
    expect(body).not.toContain('role=');
    expect(body).not.toContain('aria-label=');
  });
});
