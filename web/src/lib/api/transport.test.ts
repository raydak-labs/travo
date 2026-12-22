import { describe, expect, it } from 'vitest';
import {
  deleteDnsName,
  getSystemBackup,
  getSystemLog,
  postFirmware,
  restartNetworkInterface,
  setDhcpSettings,
} from './gen';
import { createClient } from './transport';

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });

function daemon(answer: () => Response) {
  const requests: Request[] = [];
  const client = createClient({
    baseUrl: 'http://daemon.test',
    fetch: async (request) => {
      requests.push(request);
      return answer();
    },
  });
  return { client, requests };
}

const dhcp = { enabled: true, start: 100, limit: 150, leasetime: '12h' };

// The real generated operations over a fake network: other tests mock `./gen` away.
describe('generated operations', () => {
  it('encodes path and query parameters', async () => {
    const { client, requests } = daemon(() => json({ status: 'ok' }));
    await deleteDnsName('a/b?c', { client });
    await getSystemLog({ lines: 50, filter: 'a&b' }, { client });
    expect(requests.map((r) => r.url)).toEqual([
      'http://daemon.test/api/v1/network/dns-names/a%2Fb%3Fc',
      'http://daemon.test/api/v1/system/logs?lines=50&filter=a%26b',
    ]);
  });

  it('sends JSON, and no content type when an optional body is left out', async () => {
    const { client, requests } = daemon(() => json(dhcp));
    await setDhcpSettings(dhcp, { client });
    await restartNetworkInterface('wan', undefined, { client });
    expect(requests[0]?.headers.get('Content-Type')).toBe('application/json');
    expect(await requests[0]?.json()).toEqual(dhcp);
    expect(requests[1]?.headers.has('Content-Type')).toBe(false);
  });

  it('uploads a file as multipart', async () => {
    const { client, requests } = daemon(() => json({}));
    await postFirmware({ image: new File(['image'], 'sysupgrade.bin') }, { client });
    const sent = (await requests[0]?.formData())?.get('image') as File;
    expect([sent.name, await sent.text()]).toEqual(['sysupgrade.bin', 'image']);
  });

  it('returns a download as a typed blob', async () => {
    const { client } = daemon(
      () => new Response('archive', { headers: { 'Content-Type': 'application/gzip' } }),
    );
    const { data } = await getSystemBackup({ client });
    expect([data?.type, await data?.text()]).toEqual(['application/gzip', 'archive']);
  });

  it('returns a refusal, an unreadable answer and a dead network as values', async () => {
    const refused = await setDhcpSettings(dhcp, {
      client: daemon(() => json({ error: 'busy', code: 'uci_busy' }, 409)).client,
    });
    expect([refused.data, refused.error?.code, refused.response?.status]).toEqual([
      undefined,
      'uci_busy',
      409,
    ]);
    const proxy = await setDhcpSettings(dhcp, {
      client: daemon(() => new Response('<h1>Bad gateway</h1>', { status: 502 })).client,
    });
    expect([proxy.error, proxy.response?.status]).toEqual([{}, 502]);
    const offline = await setDhcpSettings(dhcp, {
      client: createClient({
        baseUrl: 'http://daemon.test',
        fetch: () => Promise.reject(new TypeError('offline')),
      }),
    });
    expect(offline.error).toBeInstanceOf(TypeError);
    expect(offline.response).toBeUndefined();
  });

  it('passes the abort signal on', async () => {
    const { client, requests } = daemon(() => json(dhcp));
    const controller = new AbortController();
    await getSystemLog({}, { client, signal: controller.signal });
    controller.abort();
    expect(requests[0]?.signal.aborted).toBe(true);
  });
});
