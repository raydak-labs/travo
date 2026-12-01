import { render } from 'svelte/server';
import { describe, expect, it } from 'vitest';
import Separator from '$lib/components/ui/separator/separator.svelte';

describe('Separator', () => {
  it.each(['horizontal', 'vertical'] as const)(
    'styles the %s orientation bits-ui sets',
    (orientation) => {
      const { body } = render(Separator, { props: { orientation } });
      expect(body).toContain(`data-orientation="${orientation}"`);
      expect(body).toContain(`data-[orientation=${orientation}]:`);
    },
  );
});
