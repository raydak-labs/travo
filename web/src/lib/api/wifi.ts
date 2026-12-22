import { m } from '../paraglide/messages.js';
import { errorCode } from './request';
import './client';
import {
  createWiFiProfile,
  type DisconnectWiFiInputBody,
  deleteWiFiProfile,
  disconnectWiFiUplink,
  getWiFi,
  getWiFiAccessPoints,
  getWiFiGuest,
  getWiFiProfiles,
  getWiFiReconnect,
  getWiFiScan,
  getWiFiUplinkMac,
  type JoinWiFiInputBody,
  joinWiFi,
  reorderWiFiProfiles,
  type SetGuestInputBody,
  type SetMACInputBody,
  type SetupAPsInputBody,
  selectWiFiProfile,
  setupWiFiAccessPoints,
  setWiFiGuest,
  setWiFiUplinkMac,
  type UpdateAPInputBody,
  updateWiFiAccessPoint,
} from './gen';

export async function fetchWifi(signal?: AbortSignal) {
  const response = await getWiFi({ signal });
  if (!response.data) {
    const code = errorCode(response.error);
    throw Object.assign(new Error(m.wifi_unavailable()), { code });
  }
  return response.data;
}

export async function fetchWifiScan(signal?: AbortSignal) {
  const response = await getWiFiScan({ signal });
  if (!response.data) {
    const code = errorCode(response.error);
    throw Object.assign(new Error(m.wifi_unavailable()), { code });
  }
  return response.data;
}

export function joinWifi(body: JoinWiFiInputBody, signal?: AbortSignal) {
  return joinWiFi(body, { signal });
}

// Disables the uplink STA and restores the APs a Join displaced, as one guarded transaction.
export function disconnectWifiUplink(body?: DisconnectWiFiInputBody, signal?: AbortSignal) {
  return disconnectWiFiUplink(body, { signal });
}

export async function fetchWifiProfiles(signal?: AbortSignal) {
  const response = await getWiFiProfiles({ signal });
  if (!response.data) throw new Error(m.wifi_saved_unavailable());
  return response.data;
}

export async function fetchWifiReconnect(signal?: AbortSignal) {
  const response = await getWiFiReconnect({ signal });
  if (!response.data) throw new Error(m.wifi_reconnect_unavailable());
  return response.data;
}

export function saveWifiProfile(body: JoinWiFiInputBody, signal?: AbortSignal) {
  return createWiFiProfile(body, { signal });
}

export function reorderWifiProfiles(ids: string[], signal?: AbortSignal) {
  return reorderWiFiProfiles({ ids }, { signal });
}

export function forgetWifiProfile(id: string, signal?: AbortSignal) {
  return deleteWiFiProfile(id, { signal });
}

export function selectWifiProfile(id: string, signal?: AbortSignal) {
  return selectWiFiProfile(id, { signal });
}

export async function fetchAccessPoints(signal?: AbortSignal) {
  const response = await getWiFiAccessPoints({ signal });
  if (!response.data) throw new Error(m.wifi_unavailable());
  return response.data.aps;
}

export function updateAccessPoint(section: string, body: UpdateAPInputBody, signal?: AbortSignal) {
  return updateWiFiAccessPoint(section, body, { signal });
}

export async function fetchGuest(signal?: AbortSignal) {
  const response = await getWiFiGuest({ signal });
  if (!response.data) throw new Error(m.wifi_unavailable());
  return response.data;
}

export function updateGuest(body: SetGuestInputBody, signal?: AbortSignal) {
  return setWiFiGuest(body, { signal });
}

export async function fetchUplinkMAC(signal?: AbortSignal) {
  const response = await getWiFiUplinkMac({ signal });
  if (response.data) return response.data;
  const code = errorCode(response.error);
  if (code === 'wifi_no_uplink') return null;
  throw new Error(m.wifi_unavailable());
}

export function updateUplinkMAC(body: SetMACInputBody, signal?: AbortSignal) {
  return setWiFiUplinkMac(body, { signal });
}

export function setupAccessPoints(body: SetupAPsInputBody, signal?: AbortSignal) {
  return setupWiFiAccessPoints(body, { signal });
}
