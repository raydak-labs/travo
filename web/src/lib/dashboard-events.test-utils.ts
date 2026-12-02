import { vi } from 'vitest';
import { createClient } from './api/gen/client';
import { createDashboardEvents } from './dashboard-events.svelte';

export const CONNECTIVITY = '/api/v1/dashboard/connectivity';
export const RESOURCES = '/api/v1/system/info';
export const THROUGHPUT = '/api/v1/dashboard/throughput';
export const UPLINKS = '/api/v1/dashboard/uplinks';
export const EVENTS = '/api/v1/dashboard/events';
export const GETS = [CONNECTIVITY, RESOURCES, THROUGHPUT];

export const connectivityBody = {
  active_interface: 'wan',
  medium: 'ethernet',
  carrier: true,
  internet: 'online',
};
export const resourcesBody = { hostname: 'router', uptime_seconds: 10 };
// DashboardUplinks shape; values follow the AXT1800 interface dump, details trimmed to null.
export const uplinksBody = {
  uplinks: [
    { name: 'wan', configured: true, up: false, device: null, ipv4: null, ssid: null, kind: null },
    {
      name: 'wwan',
      configured: true,
      up: true,
      device: 'phy0-sta0',
      ipv4: '192.168.90.241/24',
      ssid: null,
      kind: null,
    },
    {
      name: 'usbtether',
      configured: false,
      up: false,
      device: null,
      ipv4: null,
      ssid: null,
      kind: null,
    },
  ],
  failover: null,
};
export const throughputBody = {
  interfaces: [{ name: 'wan', rx_bytes_per_second: 1, tx_bytes_per_second: 2 }],
};

export function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

export function bodyFor(path: string): Response {
  if (path === CONNECTIVITY) return json(connectivityBody);
  if (path === RESOURCES) return json(resourcesBody);
  if (path === THROUGHPUT) return json(throughputBody);
  if (path === UPLINKS) return json(uplinksBody);
  return json({ error: 'not found' }, 404);
}

export function controlledSSE(contentType = 'text/event-stream') {
  let controller!: ReadableStreamDefaultController<Uint8Array>;
  const body = new ReadableStream<Uint8Array>({
    start(stream) {
      controller = stream;
    },
  });
  const encoder = new TextEncoder();
  return {
    response: new Response(body, { status: 200, headers: { 'Content-Type': contentType } }),
    comment(text = 'connected') {
      controller.enqueue(encoder.encode(`: ${text}\n\n`));
    },
    event(name: string, data: unknown) {
      controller.enqueue(encoder.encode(`event: ${name}\ndata: ${JSON.stringify(data)}\n\n`));
    },
    close() {
      controller.close();
    },
    error(error: Error) {
      controller.error(error);
    },
  };
}

export type Handler = (request: Request) => Response | Promise<Response>;

export function harness(handler: Handler) {
  const requests: Request[] = [];
  const fetchFn = vi.fn(async (request: Request) => {
    requests.push(request);
    return handler(request);
  });
  const client = createClient({
    baseUrl: 'http://daemon.test',
    credentials: 'same-origin',
    fetch: fetchFn as unknown as typeof fetch,
  });
  let generation = 1;
  const expire = vi.fn(() => {
    generation += 1;
  });
  const dashboard = createDashboardEvents({
    client: () => client,
    generation: () => generation,
    expire,
  });
  return {
    dashboard,
    expire,
    requests,
    get generation() {
      return generation;
    },
    setGeneration(value: number) {
      generation = value;
    },
  };
}

export type Harness = ReturnType<typeof harness>;

export function paths(h: Harness, path: string): Request[] {
  return h.requests.filter((request) => new URL(request.url).pathname === path);
}

export async function flush(): Promise<void> {
  for (let i = 0; i < 12; i++) await Promise.resolve();
}

export async function eventually(assertion: () => void): Promise<void> {
  for (let i = 0; i < 20; i++) {
    await flush();
    try {
      assertion();
      return;
    } catch (error) {
      if (i === 19) throw error;
    }
  }
}
