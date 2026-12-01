import { type Client, createClient } from './gen/client';
import { client } from './gen/client.gen';

/** A client with the same transport but none of the global interceptors of `api/client.ts`. */
export function scopedAPIClient(): Client {
  return createClient({ ...client.getConfig(), credentials: 'same-origin' });
}
