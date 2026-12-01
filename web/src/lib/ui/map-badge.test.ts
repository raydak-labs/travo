import { render } from 'svelte/server';
import { describe, expect, it } from 'vitest';
import MapBadge from './MapBadge.svelte';

describe('MapBadge', () => {
  it('explains its state through a keyboard-reachable tooltip trigger, not a title attribute', () => {
    const link = render(MapBadge, {
      props: { label: 'VPN', state: 'Connected', kind: 'ok', href: '#/vpn' },
    }).body;
    expect(link).toMatch(/<a [\s\S]*data-tooltip-trigger=""[\s\S]*href="#\/vpn"/);
    expect(link).toContain('VPN<span class="sr-only">: Connected</span>');
    expect(link).not.toContain('title=');
    expect(link).not.toContain('type="button"');

    const plain = render(MapBadge, {
      props: { label: 'IPv6', state: 'Off', kind: 'neutral' },
    }).body;
    expect(plain).toMatch(/<span [^>]*data-tooltip-trigger=""[^>]*tabindex="0"/);
    expect(plain).not.toContain('title=');
    expect(plain).not.toContain('type="button"');
  });
});
