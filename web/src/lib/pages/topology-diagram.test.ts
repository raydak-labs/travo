import { render } from 'svelte/server';
import { describe, expect, it } from 'vitest';
import { type TopologyModel, topologyModel } from '../topology';
import {
  clients,
  connectivity,
  resources,
  tailscale,
  throughput,
  tunnel,
  uplinks,
} from '../topology.test-inputs';
import { sourceChip } from '../topology-labels';
import type { LoadStatus } from '../ui/load-status';
import TopologyDiagram from './TopologyDiagram.svelte';

const ready: LoadStatus = { state: 'ready' };
const retry = { uplinks: () => {}, clients: () => {} };
type Part = 'uplinks' | 'connectivity' | 'throughput' | 'clients';
const allReady: Record<Part, LoadStatus> & { vpn?: LoadStatus } = {
  uplinks: ready,
  connectivity: ready,
  throughput: ready,
  clients: ready,
};
const full = topologyModel({
  uplinks,
  connectivity,
  throughput,
  clients,
  resources,
  tailscale,
  vpn: tunnel('connected'),
});

function html(
  model: TopologyModel,
  status: Partial<Record<Part | 'vpn', LoadStatus>> = {},
): string {
  return render(TopologyDiagram, {
    props: { model, status: { ...allReady, ...status }, retry },
  }).body.replace(/<!--[^>]*-->/g, '');
}

const sourceItem = (body: string, state: string) =>
  body.match(new RegExp(`<li[^>]*data-state="${state}"[^>]*>[\\s\\S]*?</li>`))?.[0] ?? '';

describe('TopologyDiagram', () => {
  it('renders sources, router and clients in that DOM order', () => {
    const body = html(full);
    const sources = body.indexOf('data-part="sources"');
    const router = body.indexOf('data-part="router"');
    const clientsAt = body.indexOf('data-part="clients"');
    expect(sources).toBeGreaterThan(-1);
    expect(sources).toBeLessThan(router);
    expect(router).toBeLessThan(clientsAt);
  });

  it('is a named figure with aria-hidden connectors', () => {
    const body = html(full);
    expect(body).toMatch(/<figure[^>]*aria-labelledby="([^"]+)"/);
    const id = body.match(/<figure[^>]*aria-labelledby="([^"]+)"/)?.[1];
    expect(body).toContain(`<figcaption id="${id}" class="sr-only">`);
    for (const svg of body.match(/<svg[^>]*>/g) ?? []) {
      // Lucide icons carry aria-hidden too; every svg in the diagram is decorative.
      expect(svg).toContain('aria-hidden="true"');
    }
  });

  it('renders each source state with its text and connector class', () => {
    const body = html(full);
    expect(sourceItem(body, 'active')).toContain('Active');
    expect(sourceItem(body, 'active')).toContain('href="#/internet"');
    expect(sourceItem(body, 'down')).toContain('Down');
    expect(sourceItem(body, 'down')).toContain('href="#/internet"');
    expect(sourceItem(body, 'not_configured')).toContain('Not set up');
    expect(sourceItem(body, 'not_configured')).toContain('href="#/internet"');
    expect(body).toContain('topology-link topology-link-active');
    expect(body).toContain('topology-link topology-link-down');
    // A source that is not set up gets no connector:
    // usbtether is not set up, so it has no link: two source links plus the two client links.
    expect(body.match(/<path d="M [^>]*class="topology-link /g)).toHaveLength(4);
  });

  it('draws standby dashed and unknown with text', () => {
    const standby = topologyModel({
      uplinks,
      connectivity: { ...connectivity, active_interface: null, uplink_interface: null },
    });
    expect(html(standby)).toContain('topology-link-standby');
    expect(sourceItem(html(standby), 'standby')).toContain('Standby');
    const unknown = html(topologyModel({ clients }));
    expect(unknown).toContain('topology-link-unknown');
    expect(sourceItem(unknown, 'unknown')).toContain('Unknown');
  });

  it('shows rates only for active or standby sources with data', () => {
    const body = html(full);
    expect(sourceItem(body, 'active')).toContain('data-rate');
    expect(sourceItem(body, 'active')).toContain('10 kbit/s');
    expect(sourceItem(body, 'down')).not.toContain('data-rate');
    expect(sourceItem(body, 'not_configured')).not.toContain('data-rate');
  });

  it('offers a retry when the first read of a part failed', () => {
    const error: LoadStatus = { state: 'error', message: 'offline' };
    expect(html(full, { uplinks: error, clients: error })).not.toContain('Retry');
    expect(html(topologyModel({ clients }), { uplinks: error }).match(/Retry/g)).toHaveLength(1);
    expect(html(topologyModel({ uplinks }), { clients: error }).match(/Retry/g)).toHaveLength(1);
  });

  it('marks old values once for the whole map', () => {
    const error: LoadStatus = { state: 'error', message: 'offline' };
    const body = html(full, { uplinks: error, connectivity: error, clients: error });
    expect(body.match(/Last known value/g)).toHaveLength(1);
  });

  it('shows clients cut off by the kill switch as a problem', () => {
    const part = (lanBlocked: boolean) => {
      const body = render(TopologyDiagram, {
        props: { model: full, status: allReady, retry, lanBlocked },
      }).body;
      return body.slice(body.indexOf('data-part="clients"'));
    };
    expect(part(true)).toContain('topology-node-warn');
    expect(part(true)).toContain('No internet');
    expect(part(false)).not.toContain('No internet');
  });

  it('shows no working client links while the router has no internet', () => {
    const body = render(TopologyDiagram, {
      props: { model: { ...full, internet: 'captive' as const }, status: allReady, retry },
    }).body;
    const clients = body.slice(body.indexOf('data-part="clients"'));
    expect(clients).toContain('topology-node-warn');
    expect(clients, 'the uplink names the problem').not.toContain('No internet');
    expect(body.slice(0, body.indexOf('data-part="sources"'))).toContain('No internet');
  });

  it('keeps an unplugged uplink calm', () => {
    expect(sourceChip('down', 'online').kind).toBe('neutral');
  });

  it('lets dots run on the active link only while traffic flows', () => {
    expect(html(full).match(/topology-flow/g)).toHaveLength(1);
    const idle = topologyModel({
      uplinks,
      connectivity,
      throughput: {
        interfaces: [{ name: 'phy0-sta0', rx_bytes_per_second: 40, tx_bytes_per_second: 0 }],
      },
    });
    expect(html(idle)).not.toContain('topology-flow');
    expect(html(full, { throughput: { state: 'error', message: 'x' } })).not.toContain(
      'topology-flow',
    );
  });

  it('links client counts to the clients page and marks partial data', () => {
    const body = html(full);
    const part = body.slice(body.indexOf('data-part="clients"'));
    expect(part.match(/<a href="#\/clients"/g)).toHaveLength(2);
    expect(part).toContain('1 on WiFi');
    expect(part).toContain('1 wired');
    expect(body).not.toContain('Incomplete');
    const partial = topologyModel({ clients: { ...clients, partial: true } });
    expect(html(partial)).toContain('Incomplete');
  });

  it('renders unknown clients as unknown, never 0', () => {
    const body = html(topologyModel({ uplinks, connectivity }));
    const part = body.slice(body.indexOf('data-part="clients"'));
    expect(part).toContain('Unknown');
    expect(part).not.toMatch(/>0<\/span>/);
  });

  it('shows the router badges and hides Tailscale when absent', () => {
    const body = html(full);
    expect(body).toContain('OpenWrt');
    expect(body).toContain('GL.iNet GL-AXT1800');
    const badges = body.slice(body.indexOf('data-part="router-badges"'));
    // Colour carries the state; the state text is there for screen readers and the tooltip.
    expect(badges).toMatch(/data-slot="tooltip-trigger"[^>]*data-kind="ok"/);
    expect(badges).not.toContain('title=');
    expect(badges).toContain('<span class="sr-only">: Online</span>');
    expect(body).not.toContain('Tailscale');
    // IPv6 shows only once its setting is known.
    expect(badges).not.toContain('IPv6');
    const withTailscale = topologyModel({
      tailscale: { ...tailscale, installed: true, running: true, backend_state: 'Running' },
    });
    expect(html(withTailscale)).toContain('href="#/vpn/tailscale"');
  });

  it('shows IPv6 green when on and grey when off', () => {
    const on = render(TopologyDiagram, {
      props: { model: full, status: allReady, retry, ipv6: true },
    }).body;
    expect(on).toMatch(/IPv6<span class="sr-only">: On<\/span>/);
    expect(on).toMatch(/data-kind="ok"[^>]*>\s*IPv6/);
    const off = render(TopologyDiagram, {
      props: { model: full, status: allReady, retry, ipv6: false },
    }).body;
    expect(off).toMatch(/IPv6<span class="sr-only">: Off<\/span>/);
    expect(off).toMatch(/data-kind="neutral"[^>]*>\s*IPv6/);
  });

  it('lists every part in the hidden summary', () => {
    const body = html(full);
    const summary = body.match(/<ul class="sr-only"[^>]*>([\s\S]*?)<\/ul>/)?.[1] ?? '';
    expect(summary).toContain('Ethernet: Down');
    expect(summary).toContain('WiFi uplink: Active, HomeUplink, 10 kbit/s down, Unknown up');
    expect(summary).toContain('USB tethering: Not set up');
    expect(summary).toContain('OpenWrt (GL.iNet GL-AXT1800): Internet: Online, VPN: Connected');
    expect(summary).toContain('Clients: 1 on WiFi, 1 wired');
  });

  it('dims and marks a stale part, keeping its values', () => {
    const body = html(full, { clients: { state: 'error', message: 'Clients unavailable' } });
    const part = body.slice(body.indexOf('data-part="clients"'));
    expect(part).toContain('opacity-60');
    expect(part).toContain('status-stale');
    expect(part).toContain('1 on WiFi');
    expect(body.slice(0, body.indexOf('data-part="router"'))).not.toContain('status-stale');
  });

  it('dims only the rates when just throughput fails', () => {
    const body = html(full, { throughput: { state: 'error', message: 'Throughput unavailable' } });
    const active = sourceItem(body, 'active');
    expect(active).not.toContain('status-stale');
    expect(active).toMatch(/opacity-60" data-rate/);
    expect(body.slice(body.indexOf('data-part="marks"'))).toContain('status-stale');
  });

  it('marks the router stale when the VPN poll fails with a known state', () => {
    const body = html(full, { vpn: { state: 'error', message: 'VPN status unavailable' } });
    const router = body.slice(
      body.indexOf('data-part="router"'),
      body.indexOf('data-part="clients"'),
    );
    expect(router).toContain('opacity-60');
    expect(body.slice(body.indexOf('data-part="marks"'))).toContain('status-stale');
    expect(router).toContain('Connected');
  });

  it('shows a skeleton until the first data arrives', () => {
    const loading: LoadStatus = { state: 'loading' };
    const body = html(topologyModel({}), { uplinks: loading, clients: loading });
    expect(body).toContain('data-slot="skeleton"');
    expect(body).not.toContain('<figure');
  });

  it('uses no arbitrary pixel text sizes', async () => {
    const source = (await import('./TopologyDiagram.svelte?raw')).default as string;
    expect(source).not.toMatch(/text-\[/);
  });
});

describe('an active uplink without internet', () => {
  it('is a warning in words and colour, not a green Active', () => {
    for (const [status, text] of [
      ['offline', 'No internet'],
      ['captive', 'Login needed'],
    ] as const) {
      const model = topologyModel({
        uplinks,
        connectivity: { ...connectivity, internet: status },
      });
      const body = html(model);
      expect(body).toContain('topology-link-warn');
      expect(body).not.toContain('topology-link-active');
      expect(sourceItem(body, 'active')).toContain(text);
      expect(sourceItem(body, 'active')).not.toContain('Active');
    }
  });
});
