import { describe, expect, it } from 'vitest';
import { qrPath, wifiJoinText } from './wifi-share';

describe('wifiJoinText', () => {
  it('names the network and its password', () => {
    expect(wifiJoinText({ ssid: 'TravelAP', key: 'example-only', hidden: false })).toBe(
      'WIFI:T:WPA;S:TravelAP;P:example-only;;',
    );
  });

  it('escapes the characters that separate fields', () => {
    expect(wifiJoinText({ ssid: 'A;B:C', key: 'a\\b,c"d;', hidden: true })).toBe(
      'WIFI:T:WPA;S:A\\;B\\:C;P:a\\\\b\\,c\\"d\\;;H:true;;',
    );
  });

  it('has no password field for an open network', () => {
    expect(wifiJoinText({ ssid: 'Open', key: '', hidden: false })).toBe('WIFI:T:nopass;S:Open;;');
  });
});

describe('qrPath', () => {
  it('leaves a quiet zone of four modules around the code', () => {
    const { size, path } = qrPath('WIFI:T:nopass;S:Open;;');
    const xs = [...path.matchAll(/M(\d+) (\d+)/g)].flatMap((it) => [Number(it[1]), Number(it[2])]);
    expect(Math.min(...xs)).toBe(4);
    expect(Math.max(...xs)).toBe(size - 5);
  });
});
