import { describe, expect, it } from 'vitest';
import type { LanClient } from './api/clients';
import { clientRates, createRateTracker } from './client-rates';

const phone = (down: number, up: number, ap = 'phy1-ap0'): LanClient => ({
  mac: '22:4e:76:6c:2d:62',
  connection: 'wifi',
  ap,
  down_bytes: down,
  up_bytes: up,
  reserved: false,
  blocked: false,
  caller: false,
});
const list = (...clients: LanClient[]) => ({ clients, partial: false });

describe('client rates', () => {
  it('divides by the time that really passed', () => {
    const rates = clientRates(
      { clients: [phone(1000, 0)], at: 0 },
      { clients: [phone(1_001_000, 250_000)], at: 8000 },
    );
    expect(rates['22:4e:76:6c:2d:62']).toEqual({ down: 1_000_000, up: 250_000 });
  });

  it.each([
    ['joined another AP', phone(500, 500, 'phy0-ap0')],
    ['joined again', phone(10, 10)],
  ])('has no rate after the device %s', (_name, next) => {
    const before = { clients: [phone(100, 100)], at: 0 };
    expect(clientRates(before, { clients: [next], at: 10_000 })).toEqual({});
  });

  it('keeps the last rate over a quick refetch and drops it after a pause', () => {
    const track = createRateTracker();
    expect(track(list(phone(0, 0)), 0).rates).toEqual({});
    const first = track(list(phone(10_000, 0)), 10_000).rates;
    expect(first['22:4e:76:6c:2d:62']?.down).toBe(8000);
    expect(track(list(phone(10_001, 0)), 10_500).rates).toBe(first);
    expect(track(list(phone(99_000, 0)), 60_000).rates).toEqual({});
  });
});
