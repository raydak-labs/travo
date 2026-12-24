import type { LanClient, Reservation } from './api/clients';
import { m } from './paraglide/messages.js';
import { bandLabel } from './wifi';

export type ClientEditForm = { alias: string; reserved: boolean; ip: string; name: string };

export type ClientEditStep =
  | { kind: 'alias'; alias: string }
  | { kind: 'reserve'; ip: string; name: string }
  | { kind: 'unreserve' };

export type ClientEdit = { mac: string; steps: ClientEditStep[] };

/** What the edit dialog must send: only the parts that changed, alias first. */
export function planClientEdit(
  client: Pick<LanClient, 'mac' | 'alias'>,
  reservation: Pick<Reservation, 'ip' | 'name'> | undefined,
  form: ClientEditForm,
): ClientEdit {
  const steps: ClientEditStep[] = [];
  const alias = form.alias.trim();
  if (alias !== (client.alias ?? '')) steps.push({ kind: 'alias', alias });
  const ip = form.ip.trim();
  const name = form.name.trim();
  if (form.reserved) {
    if (!reservation || reservation.ip !== ip || (reservation.name ?? '') !== name) {
      steps.push({ kind: 'reserve', ip, name });
    }
  } else if (reservation) {
    steps.push({ kind: 'unreserve' });
  }
  return { mac: client.mac, steps };
}

/** How the router sees the client; `lan` never claims Ethernet (br-lan carries both). */
export function connectionLabel(c: Pick<LanClient, 'connection' | 'signal' | 'band'>): string {
  switch (c.connection) {
    case 'wifi':
      return [
        m.clients_conn_wifi(),
        c.band && bandLabel(c.band),
        c.signal !== undefined && m.clients_signal({ signal: c.signal }),
      ]
        .filter(Boolean)
        .join(' · ');
    case 'lan':
      return m.clients_conn_lan();
    default:
      return m.clients_conn_offline();
  }
}

/** "3 online · 2 WiFi · 1 LAN"; undefined while a source is missing, so it never undercounts. */
export function clientSummary(list: {
  clients: Pick<LanClient, 'connection'>[];
  partial: boolean;
}): string | undefined {
  if (list.partial || list.clients.length === 0) return undefined;
  const count = (kind: LanClient['connection']) =>
    list.clients.filter((c) => c.connection === kind).length;
  const [wifi, lan] = [count('wifi'), count('lan')];
  return m.clients_summary({ online: wifi + lan, wifi, lan });
}
