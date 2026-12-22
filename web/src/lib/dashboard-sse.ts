import { EventSourceParserStream } from 'eventsource-parser/stream';
import { getGetDashboardEventsUrl } from './api/gen';
import { APIRequestError } from './api/request';
import { type Client, send } from './api/transport';

export type EventStreamOptions = {
  client: Client;
  signal: AbortSignal;
  /** The response proved to be a live event stream. */
  onOpen: () => void;
  onEvent: (name: string, data: unknown) => void;
};

/** Calls `onEvent` for each complete event until the body ends; aborting cancels the body. */
export async function readEvents(
  body: ReadableStream<Uint8Array<ArrayBuffer>>,
  signal: AbortSignal,
  onEvent: EventStreamOptions['onEvent'],
): Promise<void> {
  const reader = body
    .pipeThrough(new TextDecoderStream(), { signal })
    .pipeThrough(new EventSourceParserStream())
    .getReader();
  try {
    for (;;) {
      const { done, value } = await reader.read();
      if (done || signal.aborted) return;
      onEvent(value.event ?? 'message', parseData(value.data));
    }
  } finally {
    // A throwing `onEvent` must not leave the connection open.
    await reader.cancel().catch(() => {});
  }
}

/** Data that is not JSON stays text: only the event's consumer knows whether that is an error. */
function parseData(data: string): unknown {
  try {
    return JSON.parse(data);
  } catch {
    return data;
  }
}

/**
 * Reads GET /dashboard/events once until it ends or fails. Reconnecting is the caller's
 * job (fresh ownership checks, no resume ID). Resolves `unauthorized` on 401.
 * Orval's own `getDashboardEvents` yields the data without the event name, so it cannot be used.
 */
export async function readEventStream(
  options: EventStreamOptions,
): Promise<'retry' | 'unauthorized'> {
  const { client, signal } = options;
  try {
    signal.throwIfAborted();
    const response = await send(getGetDashboardEventsUrl(), { client, signal });
    if (signal.aborted) {
      await response.body?.cancel();
      return 'retry';
    }
    const body = checkEventResponse(response);
    options.onOpen();
    await readEvents(body, signal, options.onEvent);
    return 'retry';
  } catch (error) {
    return error instanceof APIRequestError && error.status === 401 ? 'unauthorized' : 'retry';
  }
}

/** The body of a 200 text/event-stream response; throws for any other response. */
export function checkEventResponse(response: Response): ReadableStream<Uint8Array<ArrayBuffer>> {
  if (response.status === 401) throw new APIRequestError('Session expired', 401);
  if (response.status !== 200) throw new Error(`Events HTTP ${response.status}`);
  const contentType = response.headers.get('Content-Type')?.split(';', 1)[0]?.trim().toLowerCase();
  if (contentType !== 'text/event-stream') {
    throw new Error(`Events content type: ${contentType ?? 'missing'}`);
  }
  if (!response.body) throw new Error('Events response has no body');
  return response.body;
}
