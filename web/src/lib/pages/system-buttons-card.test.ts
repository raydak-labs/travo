import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import { getGetButtonsQueryKey } from '../api/gen';
import { resetQueries, seedQuery } from '../query.test-helper';
import SystemButtonsCard from './SystemButtonsCard.svelte';

const reset = {
  name: 'reset',
  label: 'reset',
  hotplug: 'reset',
  configurable: false,
  action: 'none',
} as const;
const slide = { name: 'switch', label: 'switch', hotplug: 'BTN_0', configurable: true } as const;

describe('Buttons card', () => {
  beforeEach(resetQueries);
  it('keeps reset stock and offers the switch actions', () => {
    seedQuery(getGetButtonsQueryKey(), { buttons: [reset, { ...slide, action: 'none' }] });
    const body = render(SystemButtonsCard).body;
    expect(body).toContain('Stock behaviour');
    expect(body).toContain('factory reset');
    // The action list opens in a popover; the closed trigger shows the current action.
    expect(body).toContain('data-slot="select-trigger"');
    expect(body).not.toContain('Last slide');
  });

  it('shows the mapped action and the last slide', () => {
    seedQuery(getGetButtonsQueryKey(), {
      buttons: [
        reset,
        { ...slide, action: 'vpn', last: { at: 100, position: 'released', outcome: 'applied' } },
      ],
    });
    const body = render(SystemButtonsCard).body;
    expect(body).toContain('Last slide');
    expect(body).toContain('off position, done');
  });

  it('says why the last slide failed when the router knows', () => {
    const last = { at: 100, position: 'pressed', outcome: 'failed' } as const;
    seedQuery(getGetButtonsQueryKey(), {
      buttons: [{ ...slide, action: 'vpn', last: { ...last, reason: 'vpn_ipv6_enabled' } }],
    });
    expect(render(SystemButtonsCard).body).toContain('on position, failed: Turn IPv6 off');

    resetQueries();
    seedQuery(getGetButtonsQueryKey(), { buttons: [{ ...slide, action: 'vpn', last }] });
    const body = render(SystemButtonsCard).body;
    expect(body).toContain('on position, failed');
    expect(body).not.toContain('failed:');
  });

  it('no buttons: says so', () => {
    seedQuery(getGetButtonsQueryKey(), { buttons: [] });
    expect(render(SystemButtonsCard).body).toContain('no hardware buttons');
  });
});
