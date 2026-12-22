import { type Client, client, createClient } from './transport';

/** A client with the same transport but none of the hooks of `api/client.ts`. */
export function scopedAPIClient(): Client {
  const { baseUrl, fetch } = client.getConfig();
  return createClient({ baseUrl, fetch });
}
