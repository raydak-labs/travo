import type { ApiError } from './gen';

export type FetchRequest = (request: Request) => Promise<Response>;

export type ClientConfig = {
  baseUrl: string;
  fetch?: FetchRequest;
  onRequest?: (request: Request) => Request;
  onResponse?: (response: Response, request: Request) => void;
};

/** Where and how API calls are sent. Pass one per call to leave out the hooks of the default client. */
export type Client = {
  getConfig: () => ClientConfig;
  setConfig: (config: Partial<ClientConfig>) => void;
};

export function createClient(initial: Partial<ClientConfig> = {}): Client {
  let config: ClientConfig = { baseUrl: '', ...initial };
  return {
    getConfig: () => config,
    setConfig: (next) => {
      config = { ...config, ...next };
    },
  };
}

/** The default client; `api/client.ts` adds the CSRF and session-expiry hooks. */
export const client = createClient();

export type RequestOptions = {
  client?: Client;
  signal?: AbortSignal;
  headers?: Record<string, string>;
};

/** `response` is missing when no answer arrived, for example offline or aborted. */
export type ApiResult<T> =
  | { data: T; error?: undefined; response: Response }
  | { data?: undefined; error: Partial<ApiError>; response?: Response };

/** Sends one request through a client's hooks. Rejects only when no answer arrived. */
export async function send(
  url: string,
  { client: via = client, ...init }: RequestInit & { client?: Client },
): Promise<Response> {
  const { baseUrl, fetch, onRequest, onResponse } = via.getConfig();
  let request = new Request(baseUrl + url, { credentials: 'same-origin', ...init });
  // Orval names a content type even when an optional body is left out.
  if (init.body === undefined) request.headers.delete('Content-Type');
  request = onRequest?.(request) ?? request;
  const response = await (fetch ?? globalThis.fetch)(request);
  onResponse?.(response, request);
  return response;
}

async function readBody(response: Response): Promise<unknown> {
  const type = response.headers.get('Content-Type') ?? '';
  if (!/^application\/([\w.-]+\+)?json\b/.test(type)) return response.blob();
  const text = await response.text();
  return text ? JSON.parse(text) : {};
}

async function readError(response: Response): Promise<Partial<ApiError>> {
  const text = await response.text();
  try {
    return JSON.parse(text) ?? {};
  } catch {
    return {};
  }
}

/** The transport of every generated operation (`orval.config.ts`). Never rejects: failures are values. */
export async function apiRequest<T>(
  url: string,
  // `init` is what Orval passes; callers of an operation only see `RequestOptions`.
  init: RequestOptions & Pick<RequestInit, 'method' | 'body'> = {},
): Promise<ApiResult<T>> {
  let response: Response | undefined;
  try {
    response = await send(url, init);
    if (!response.ok) return { error: await readError(response), response };
    return { data: (await readBody(response)) as T, response };
  } catch (error) {
    // A transport failure stays the thrown error: it has no `code`, so it maps to the default message.
    return { error: (error ?? {}) as Partial<ApiError>, response };
  }
}
