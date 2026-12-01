import { describe, expect, it } from 'vitest';
import { chartStubScript, historyBody, usageBody } from './chart-stubs.mjs';

/** Runs the page script against a fake window whose real fetch echoes what it receives. */
function install() {
  const received = [];
  const window = {
    fetch: async (input, init) => {
      const request = new Request(input, init);
      received.push({ path: new URL(request.url).pathname, body: await request.text() });
      return new Response('passed through');
    },
  };
  new Function('window', 'location', chartStubScript())(window, { href: 'http://router/' });
  return { window, received };
}

describe('chartStubScript', () => {
  it('answers the history and usage reads from the stub bodies', async () => {
    const { window, received } = install();
    const week = await window.fetch('http://router/api/v1/stats/history?hours=168');
    expect(await week.json()).toEqual(historyBody(168));
    const usage = await window.fetch(new Request('http://router/api/v1/network/usage'));
    expect(await usage.json()).toEqual(usageBody());
    expect(received).toEqual([]);
  });

  it('passes other requests through with their body, also when given a Request', async () => {
    const { window, received } = install();
    const login = new Request('http://router/api/v1/auth/login', {
      method: 'POST',
      body: '{"password":"x"}',
    });
    expect(await (await window.fetch(login)).text()).toBe('passed through');
    await window.fetch('http://router/api/v1/network/usage', { method: 'PUT', body: 'budget' });
    expect(received).toEqual([
      { path: '/api/v1/auth/login', body: '{"password":"x"}' },
      { path: '/api/v1/network/usage', body: 'budget' },
    ]);
  });
});
