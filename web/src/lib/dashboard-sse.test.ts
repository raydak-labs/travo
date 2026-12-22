import { describe, expect, it } from 'vitest';
import { createClient } from './api/transport';
import { readEventStream, readEvents } from './dashboard-sse';
import { deferred } from './deferred.test-utils';

type StreamEvent = { event: string; data: unknown };

function stream(chunks: Uint8Array<ArrayBuffer>[]): ReadableStream<Uint8Array<ArrayBuffer>> {
  return new ReadableStream({
    start(controller) {
      for (const chunk of chunks) controller.enqueue(chunk);
      controller.close();
    },
  });
}

function consume(
  body: ReadableStream<Uint8Array<ArrayBuffer>>,
  events: StreamEvent[],
  signal = new AbortController().signal,
): Promise<void> {
  return readEvents(body, signal, (event, data) => events.push({ event, data }));
}

const encode = (text: string) => new TextEncoder().encode(text);

describe('dashboard SSE framing', () => {
  it('handles comments, named events, multi-line data and CRLF split between chunks', async () => {
    const events: StreamEvent[] = [];
    await consume(
      stream([
        encode(': connected\r'),
        encode('\n\nevent: resources\r\ndata: {"load":[0.1,\r'),
        encode('\ndata: 0.2,0.3]}\r\n\r\nevent: throughput\ndata: {"interfaces":[]}\n\n'),
      ]),
      events,
    );
    expect(events.map(({ event, data }) => ({ event, data }))).toEqual([
      { event: 'resources', data: { load: [0.1, 0.2, 0.3] } },
      { event: 'throughput', data: { interfaces: [] } },
    ]);
  });

  it('does not resume an event ID on a replacement subscription', async () => {
    const requests: Request[] = [];
    const bodies = [
      'id: 42\nretry: 9000\nevent: connectivity\ndata: {"internet":"online"}\n\n',
      ': connected\n\n',
    ];
    const client = createClient({
      baseUrl: 'http://daemon.test',
      fetch: async (request) => {
        requests.push(request);
        return new Response(bodies[requests.length - 1], {
          headers: { 'Content-Type': 'text/event-stream' },
        });
      },
    });
    const { signal } = new AbortController();
    for (const _ of bodies) {
      await readEventStream({ client, signal, onOpen: () => {}, onEvent: () => {} });
    }
    expect(requests).toHaveLength(2);
    expect(requests[1]?.headers.get('Last-Event-ID')).toBeNull();
  });

  it('discards an incomplete event at EOF', async () => {
    const events: StreamEvent[] = [];
    await consume(stream([encode('event: connectivity\ndata: {"internet":"online"}')]), events);
    expect(events).toEqual([]);
  });

  it('decodes a UTF-8 code point split across chunks', async () => {
    const encoded = encode(
      ': connected\n\nevent: connectivity\ndata: {"active_interface":"é","internet":"online"}\n\n',
    );
    const split = encoded.indexOf(0xc3);
    const events: StreamEvent[] = [];
    await consume(stream([encoded.slice(0, split + 1), encoded.slice(split + 1)]), events);
    expect(events.map(({ event, data }) => ({ event, data }))).toEqual([
      {
        event: 'connectivity',
        data: { active_interface: 'é', internet: 'online' },
      },
    ]);
  });

  it('cancels a pending read when ownership is aborted', async () => {
    const controller = new AbortController();
    const cancelled = deferred<void>();
    const body = new ReadableStream<Uint8Array<ArrayBuffer>>({
      pull() {
        return new Promise(() => {});
      },
      cancel() {
        cancelled.resolve();
      },
    });
    const consumed = consume(body, [], controller.signal);
    await Promise.resolve();
    await Promise.resolve();
    controller.abort();
    await expect(consumed).rejects.toThrow();
    await cancelled.promise;
  });
});
