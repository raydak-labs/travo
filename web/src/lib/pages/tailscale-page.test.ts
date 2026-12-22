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

  it('unfinished install: offers to finish it although the change is still marked busy', () => {
    const body = page({ ...base, busy: true, install_unfinished: true });
    const button = body.match(/<button[^>]*>(?:(?!<\/button>)[\s\S])*Finish install/)?.[0];
    expect(button).toBeDefined();
    expect(button).not.toMatch(/\sdisabled[=\s>]/);
    expect(switchState(body, 'tailscale-running')).toEqual({ checked: true, disabled: true });
  });

  it('failed package install: Install stays usable as the retry', () => {
    const body = page({
      ...base,
      installed: false,
      running: false,
      busy: true,
      install_unfinished: true,
    });
    const button = body.match(/<button[^>]*>(?:(?!<\/button>)[\s\S])*Install Tailscale/)?.[0];
    expect(button).toBeDefined();
    expect(button).not.toMatch(/\sdisabled[=\s>]/);
  });
});
