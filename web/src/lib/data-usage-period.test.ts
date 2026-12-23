import { expect, it } from 'vitest';
import { usagePeriod } from './data-usage';

it('names the first and the last day of a period, not the day after', () => {
  expect(usagePeriod('2026-11-05', '2026-12-05')).toBe('5 Nov – 4 Dec');
  expect(usagePeriod('2026-12-31', '2027-01-01')).toBe('31 Dec');
});
