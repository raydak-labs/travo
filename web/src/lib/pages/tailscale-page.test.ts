import { render } from 'svelte/server';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { getGetTailscaleQueryKey } from '../api/gen';
import { resetQueries, seedQuery } from '../query.test-helper';
import { switchState } from '../ui/switch-html.test-helper';
import Tailscale from './Tailscale.svelte';

vi.mock('./TailscaleOptions.svelte', () => ({ default: () => {} }));

const base = {
  installed: true,
  version: '1.104.1',
  running: true,
  busy: false,
  blocked: false,
  install_unfinished: false,
  backend_state: 'Running',
  auth_url: '',
  self: {
    id: 'n',
    host_name: 'router',
    dns_name: 'router.tail.ts.net.',
    ips: ['100.64.0.1'],
    online: true,
  },
  magic_dns: { enabled: true, suffix: 'tail.ts.net' },
  exit_nodes: [],
  prefs: { exit_node: '', advertise_routes: [], ssh: false, accept_dns: false, want_running: true },
  health: [],
  settings: { exit_node: '', advertise_lan: false, ssh: false },
  firewall_in_sync: true,
};

function page(data: unknown) {
  seedQuery(getGetTailscaleQueryKey(), data);
  return render(Tailscale).body;
}

function button(body: string, label: string): string {
  const found = body.match(new RegExp(`<button[^>]*>(?:(?!</button>)[\\s\\S])*${label}`))?.[0];
  if (!found) throw new Error(`no button ${label}`);
  return found;
}

describe('Tailscale page', () => {
  beforeEach(resetQueries);

  it('connected: the header carries the on switch and Log out', () => {
    const body = page(base);
    expect(switchState(body, 'tailscale-running')).toEqual({ checked: true, disabled: false });
    expect(body).toContain('Log out');
    expect(body).toContain('100.64.0.1');
  });

  it('off: the switch is off, the login is kept and no Log out is offered', () => {
    const body = page({ ...base, running: false, backend_state: '' });
    expect(switchState(body, 'tailscale-running')).toEqual({ checked: false, disabled: false });
    expect(body).not.toContain('Log out');
    expect(body).toContain('Your login is kept');
  });

  it('absent: Install instead of a switch', () => {
    const body = page({ ...base, installed: false, running: false, version: '' });
    expect(switchState(body, 'tailscale-running')).toBeNull();
    expect(body).toContain('Install');
  });

  it('puts the Tailscale label, state and switch in one header toggle', () => {
    const body = page(base).replace(/<!--[^>]*-->/g, '');
    const header = body.slice(body.indexOf('data-slot="header-toggle"'), body.indexOf('</header>'));
    expect(header).toMatch(/<label[^>]*for="tailscale-running"[^>]*>Tailscale<\/label>/);
    expect(header).toContain('Connected');
    expect(header.indexOf('tailscale-running"')).toBeLessThan(header.indexOf('Log out'));
  });

  it('busy: the header toggle says so and its switch is disabled', () => {
    const body = page({ ...base, busy: true }).replace(/<!--[^>]*-->/g, '');
    expect(body).toMatch(/data-slot="header-toggle"[\s\S]*status-info">Change in progress</);
    expect(switchState(body, 'tailscale-running')).toEqual({ checked: true, disabled: true });
  });

  it('running change: Log out is disabled too', () => {
    expect(button(page({ ...base, busy: true }), 'Log out')).toMatch(/\sdisabled[=\s>]/);
  });

  it('interrupted change: says so and leaves the switch and Log out usable', () => {
    const body = page({ ...base, busy: true, blocked: true });
    expect(body).toMatch(/status-warn">(?:<!--[^>]*-->)*Last change unfinished</);
    expect(body).not.toContain('Change in progress');
    expect(switchState(body, 'tailscale-running')).toEqual({ checked: true, disabled: false });
    expect(button(body, 'Log out')).not.toMatch(/\sdisabled[=\s>]/);
  });

  it('interrupted login: Log in stays usable as the retry', () => {
    const body = page({ ...base, backend_state: 'NeedsLogin', busy: true, blocked: true });
    expect(button(body, 'Log in')).not.toMatch(/\sdisabled[=\s>]/);
  });

  it('interrupted change without the package: Install stays usable, it clears the guard', () => {
    const absent = { ...base, installed: false, running: false, busy: true, blocked: true };
    expect(button(page(absent), 'Install Tailscale')).not.toMatch(/\sdisabled[=\s>]/);
  });

  it('running install: Install is disabled', () => {
    const running = { ...base, installed: false, running: false, busy: true };
    expect(button(page({ ...running, install_unfinished: true }), 'Install Tailscale')).toMatch(
      /\sdisabled[=\s>]/,
    );
  });

  it('unfinished install: offers to finish it and keeps the switch disabled', () => {
    const body = page({ ...base, busy: true, blocked: true, install_unfinished: true });
    expect(button(body, 'Finish install')).not.toMatch(/\sdisabled[=\s>]/);
    expect(switchState(body, 'tailscale-running')).toEqual({ checked: true, disabled: true });
  });

  it('failed package install: Install stays usable as the retry', () => {
    const body = page({
      ...base,
      installed: false,
      running: false,
      busy: true,
      blocked: true,
      install_unfinished: true,
    });
    expect(button(body, 'Install Tailscale')).not.toMatch(/\sdisabled[=\s>]/);
  });
});
