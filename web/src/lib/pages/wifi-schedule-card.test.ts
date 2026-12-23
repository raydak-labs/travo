import { render } from 'svelte/server';
import { beforeEach, describe, expect, it } from 'vitest';
import { getGetWiFiScheduleQueryKey } from '../api/gen';
import type { ScheduleView } from '../api/wifi-schedule';
import { resetQueries, seedQuery } from '../query.test-helper';
import WiFiScheduleCard from './WiFiScheduleCard.svelte';

const ap = {
  band: '5g',
  enabled: true,
  guest: false,
  radio: 'radio1',
  security: 'protected',
} as const;
const rule = {
  id: 'a1b2c3d4',
  section: 'default_radio1',
  off: '23:00',
  on: '07:00',
  days: [1, 2, 3, 4, 5],
  enabled: true,
  acknowledge_lockout: false,
};

describe('wifi schedule card', () => {
  beforeEach(resetQueries);

  it('lists rules by SSID with window, state, last toggle and the router zone', () => {
    const view: ScheduleView = {
      rules: [rule, { ...rule, id: 'ffff0000', days: [0, 6], enabled: false }],
      runs: [
        {
          id: rule.id,
          at: Date.UTC(2026, 10, 16, 22, 0) / 1000,
          action: 'off',
          outcome: 'applied',
        },
      ],
      cronRunning: true,
      aps: [{ ...ap, section: 'default_radio1', ssid: 'Home' }],
      zone: 'Europe/Berlin',
    };
    seedQuery(getGetWiFiScheduleQueryKey(), view);
    const body = render(WiFiScheduleCard).body;
    expect(body).toContain('local time (Europe/Berlin)');
    expect(body).toContain('Off 23:00, on 07:00, Mon to Fri');
    expect(body).toContain('Off 23:00, on 07:00, Sat and Sun');
    expect(body).toContain('Last: Mon 23:00, off, done');
    expect(body).toContain('aria-label="Edit schedule for Home"');
    // A paused rule shows its switch off, labelled with the action it offers.
    expect(body).toMatch(
      /aria-label="Resume"[^>]*aria-checked="false"|aria-checked="false"[^>]*aria-label="Resume"/,
    );
    expect(body).not.toContain('cron service is stopped');
  });

  it('warns that a schedule will not run while cron is stopped', () => {
    seedQuery(getGetWiFiScheduleQueryKey(), {
      rules: [rule],
      runs: [],
      cronRunning: false,
      aps: [{ ...ap, section: 'default_radio1', ssid: 'Home' }],
    } satisfies ScheduleView);
    expect(render(WiFiScheduleCard).body).toContain('cron service is stopped');
  });

  it('empty: says so and offers Add; a stopped cron matters only with a schedule', () => {
    const view: ScheduleView = {
      rules: [],
      runs: [],
      cronRunning: false,
      aps: [{ ...ap, section: 's', ssid: 'Home' }],
    };
    seedQuery(getGetWiFiScheduleQueryKey(), view);
    const body = render(WiFiScheduleCard).body;
    expect(body).toContain('No schedule');
    expect(body).not.toContain('cron service is stopped');
    expect(body).toContain('local time, set under System settings');
    expect(body).toContain('Add schedule');
  });
});
