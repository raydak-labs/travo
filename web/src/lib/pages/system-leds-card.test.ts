import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import { getLedsQueryKey } from '../api/gen/@tanstack/svelte-query.gen';
import { resetQueries, seedQuery } from '../query.test-helper';
import { switchState } from '../ui/switch-html.test-helper';
import SystemLEDsCard from './SystemLEDsCard.svelte';

const leds = [
  { name: 'blue:run', trigger: 'none', on: true, held_off: false },
  { name: 'white:system', trigger: 'none', on: false, held_off: false },
];
const schedule = { enabled: false, off_at: '23:00', on_at: '07:00' };

describe('LEDs card', () => {
  beforeEach(resetQueries);
  it('lists LEDs by readable name with the kernel name as hint, all on', () => {
    seedQuery(getLedsQueryKey(), { leds, off: false, schedule });
    const body = render(SystemLEDsCard).body;
    expect(body).toContain('Power (blue)');
    expect(body).toContain('blue:run');
    expect(body).toContain('System (white)');
    expect(body).toContain('white:system');
    expect(switchState(body, 'leds-all')).toEqual({ checked: true, disabled: false });
    // Each LED has its own switch; on means not held off.
    expect(switchState(body, 'led-blue:run')).toEqual({ checked: true, disabled: false });
    expect(switchState(body, 'led-white:system')).toEqual({ checked: true, disabled: false });
    expect(body).not.toContain('Held off by Travo');
    expect(body).toContain('Night schedule');
  });

  it('held off: the all-LEDs switch is off and says why', () => {
    seedQuery(getLedsQueryKey(), {
      leds: leds.map((l) => ({ ...l, on: false, held_off: true })),
      off: true,
      schedule,
    });
    const body = render(SystemLEDsCard).body;
    expect(switchState(body, 'leds-all')).toEqual({ checked: false, disabled: false });
    expect(switchState(body, 'led-blue:run')?.checked).toBe(false);
    expect(body).toContain('Held off by Travo');
  });

  it('shows the dark window only while night mode is on', () => {
    seedQuery(getLedsQueryKey(), { leds, off: false, schedule });
    const off = render(SystemLEDsCard).body;
    expect(switchState(off, 'leds-night')?.checked).toBe(false);
    expect(off.match(/<input[^>]*type="time"[^>]*>/g) ?? []).toHaveLength(0);
    seedQuery(getLedsQueryKey(), { leds, off: false, schedule: { ...schedule, enabled: true } });
    const on = render(SystemLEDsCard).body.match(/<input[^>]*type="time"[^>]*>/g) ?? [];
    expect(on).toHaveLength(2);
    for (const input of on) expect(input).not.toContain('disabled=""');
  });

  it('no LEDs: says so', () => {
    seedQuery(getLedsQueryKey(), { leds: [], off: false, schedule });
    expect(render(SystemLEDsCard).body).toContain('no LEDs');
  });
});
