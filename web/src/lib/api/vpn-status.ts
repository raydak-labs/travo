import { m } from '../paraglide/messages.js';
import { client } from './client';
import { getVpndns, getVpnKillSwitch, getVpnProfiles, getVpnSplit, getVpnStatus } from './gen';
import { APIRequestError } from './request';
import type { Client } from './transport';

export async function fetchVpnStatus(signal?: AbortSignal, requestClient: Client = client) {
  const { data, response } = await getVpnStatus({ signal, client: requestClient });
  if (!data) {
    throw new APIRequestError(m.vpn_status_unavailable(), response?.status);
  }
  return data;
}

export async function fetchKillSwitch(signal?: AbortSignal, requestClient: Client = client) {
  const { data, response } = await getVpnKillSwitch({ signal, client: requestClient });
  if (!data) {
    throw new APIRequestError(m.vpn_kill_unavailable(), response?.status);
  }
  return data;
}

export async function fetchVpnProfiles(signal?: AbortSignal, requestClient: Client = client) {
  const { data, response } = await getVpnProfiles({ signal, client: requestClient });
  if (!data) {
    throw new APIRequestError(m.vpn_unavailable(), response?.status);
  }
  return data;
}

export async function fetchSplit(signal?: AbortSignal, requestClient: Client = client) {
  const { data, response } = await getVpnSplit({ signal, client: requestClient });
  if (!data) {
    throw new APIRequestError(m.vpn_split_unavailable(), response?.status);
  }
  return { routes: data.routes ?? [] };
}
export async function fetchVpnDns(signal?: AbortSignal, requestClient: Client = client) {
  const { data, response } = await getVpndns({ signal, client: requestClient });
  if (!data) {
    throw new APIRequestError(m.vpn_dns_unavailable(), response?.status);
  }
  return data;
}
