import { encode } from 'uqr';
import type { APShare } from './api/gen';

/** Backslash, separators and quotes mark the fields, so inside a value they are escaped. */
const escaped = (value: string) => value.replace(/[\\;,:"]/g, '\\$&');

/** The text phone cameras read as "join this WiFi". WPA covers WPA2 and WPA3. */
export function wifiJoinText({ ssid, key, hidden }: APShare): string {
  const fields = [key ? 'T:WPA' : 'T:nopass', `S:${escaped(ssid)}`];
  if (key) fields.push(`P:${escaped(key)}`);
  if (hidden) fields.push('H:true');
  return `WIFI:${fields.join(';')};;`;
}

/** The code as one SVG path of 1x1 squares, with the quiet zone scanners need. */
export function qrPath(text: string): { size: number; path: string } {
  const { size, data } = encode(text, { ecc: 'M', border: 4 });
  const path = data
    .flatMap((row, y) => row.map((dark, x) => (dark ? `M${x} ${y}h1v1h-1z` : '')))
    .join('');
  return { size, path };
}
