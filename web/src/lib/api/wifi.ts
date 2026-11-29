import { m } from '../paraglide/messages.js';
import './client';
import {
  type CreateWiFiProfileData,
  createWiFiProfile,
  type DisconnectWiFiUplinkData,
  deleteWiFiProfile,
  disconnectWiFiUplink,
  getWiFi,
  getWiFiAccessPoints,
  getWiFiGuest,
  getWiFiProfiles,
  getWiFiReconnect,
  getWiFiScan,
  getWiFiUplinkMac,
  type JoinWiFiData,
  joinWiFi,
  reorderWiFiProfiles,
  type SetupWiFiAccessPointsData,
  type SetWiFiGuestData,
  type SetWiFiUplinkMacData,
  selectWiFiProfile,
  setupWiFiAccessPoints,
  setWiFiGuest,
  setWiFiUplinkMac,
  type UpdateWiFiAccessPointData,
  updateWiFiAccessPoint,
} from './gen';

export async function fetchWifi(signal?: AbortSignal) {
  const response = await getWiFi({ signal });
  if (!response.data) {
    const code = (response.error as { code?: string } | undefined)?.code;
    throw Object.assign(new Error(m.wifi_unavailable()), { code });
  }
  return response.data;
}

export async function fetchWifiScan(signal?: AbortSignal) {
  const response = await getWiFiScan({ signal });
  if (!response.data) {
    const code = (response.error as { code?: string } | undefined)?.code;
    throw Object.assign(new Error(m.wifi_unavailable()), { code });
  }
  return response.data;
}

export function joinWifi(body: JoinWiFiData['body'], signal?: AbortSignal) {
  return joinWiFi({ body, signal });
}

// Disables the uplink STA and restores the APs a Join displaced, as one guarded transaction.
export function disconnectWifiUplink(
  body?: DisconnectWiFiUplinkData['body'],
  signal?: AbortSignal,
) {
  return disconnectWiFiUplink({ body, signal });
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

export function saveWifiProfile(body: CreateWiFiProfileData['body'], signal?: AbortSignal) {
  return createWiFiProfile({ body, signal });
}

export function reorderWifiProfiles(ids: string[], signal?: AbortSignal) {
  return reorderWiFiProfiles({ body: { ids }, signal });
}

export function forgetWifiProfile(id: string, signal?: AbortSignal) {
  return deleteWiFiProfile({ path: { id }, signal });
}

export function selectWifiProfile(id: string, signal?: AbortSignal) {
  return selectWiFiProfile({ path: { id }, signal });
}

export async function fetchAccessPoints(signal?: AbortSignal) {
  const response = await getWiFiAccessPoints({ signal });
  if (!response.data) throw new Error(m.wifi_unavailable());
  return response.data.aps;
}

export function updateAccessPoint(
  section: string,
  body: UpdateWiFiAccessPointData['body'],
  signal?: AbortSignal,
) {
  return updateWiFiAccessPoint({ path: { section }, body, signal });
}

export async function fetchGuest(signal?: AbortSignal) {
  const response = await getWiFiGuest({ signal });
  if (!response.data) throw new Error(m.wifi_unavailable());
  return response.data;
}

export function updateGuest(body: SetWiFiGuestData['body'], signal?: AbortSignal) {
  return setWiFiGuest({ body, signal });
}

export async function fetchUplinkMAC(signal?: AbortSignal) {
  const response = await getWiFiUplinkMac({ signal });
  if (response.data) return response.data;
  const code = (response.error as { code?: string } | undefined)?.code;
  if (code === 'wifi_no_uplink') return undefined;
  throw new Error(m.wifi_unavailable());
}

export function updateUplinkMAC(body: SetWiFiUplinkMacData['body'], signal?: AbortSignal) {
  return setWiFiUplinkMac({ body, signal });
}

export function setupAccessPoints(body: SetupWiFiAccessPointsData['body'], signal?: AbortSignal) {
  return setupWiFiAccessPoints({ body, signal });
}
