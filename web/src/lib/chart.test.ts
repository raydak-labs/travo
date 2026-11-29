import { describe, expect, it } from 'vitest';
import {
  alignTimeSeries,
  axisTickLabels,
  type ChartSeries,
  chartXRange,
  formatAxisTick,
  formatChartValue,
  formatReadoutTime,
  formatTimeTick,
  isolatedIndices,
  readoutAt,
  resolveChartColors,
  stepIndex,
  valueAxisIncrs,
} from './chart';

const series = (id: string, values: (number | null)[]): ChartSeries => ({
  id,
  label: id === 'rx' ? 'Down' : 'Up',
  tone: id === 'rx' ? 'accent' : 'ok',
  values,
});

/** Unix seconds of a local wall-clock time, so the expectations hold in any runner timezone. */
const local = (month: number, day: number, hour = 0, minute = 0) =>
  new Date(2026, month, day, hour, minute).getTime() / 1000;

describe('alignTimeSeries', () => {
  it('inserts one null sentinel where a step exceeds 1.5 intervals and maps back to the data', () => {
    const aligned = alignTimeSeries(
      [0, 600, 1800, 2400, 3600],
      [series('rx', [1, 2, 3, null, 5]), series('tx', [6, 7, 8, 9, 10])],
      600,
    );
    expect(aligned.timestamps).toEqual([0, 600, 1200, 1800, 2400, 3000, 3600]);
    expect(aligned.series).toEqual([
      [1, 2, null, 3, null, null, 5],
      [6, 7, null, 8, 9, null, 10],
    ]);
    expect(aligned.realIndexByAligned).toEqual([0, 1, null, 2, 3, null, 4]);
  });

  it('keeps adjacent and up to 1.5 interval steps joined', () => {
    const aligned = alignTimeSeries([0, 600, 1500], [series('rx', [1, 2, 3])], 600);
    expect(aligned.timestamps).toEqual([0, 600, 1500]);
    expect(aligned.series).toEqual([[1, 2, 3]]);
    expect(aligned.realIndexByAligned).toEqual([0, 1, 2]);
  });

  it('is empty without timestamps', () => {
    expect(alignTimeSeries([], [series('rx', [])], 600)).toEqual({
      timestamps: [],
      series: [[]],
      realIndexByAligned: [],
    });
  });
});

describe('isolatedIndices', () => {
  it('lists values with no recorded neighbour on either side', () => {
    expect(isolatedIndices([5])).toEqual([0]);
    expect(isolatedIndices([1, null, 2, 3, null, 4])).toEqual([0, 5]);
    expect(isolatedIndices([null, 1, null])).toEqual([1]);
    expect(isolatedIndices([1, 2])).toEqual([]);
    expect(isolatedIndices([])).toEqual([]);
  });
});

describe('chartXRange', () => {
  it('returns the window and pads an empty or reversed one around its start', () => {
    expect(chartXRange({ start: 100, end: 700, intervalSeconds: 600 })).toEqual([100, 700]);
    expect(chartXRange({ start: 86400, end: 86400, intervalSeconds: 86400 })).toEqual([
      43200, 129600,
    ]);
    expect(chartXRange({ start: 5, end: 5, intervalSeconds: 0 })).toEqual([4, 6]);
    expect(chartXRange({ start: 100, end: 0, intervalSeconds: 10 })).toEqual([95, 105]);
  });
});

describe('formatChartValue', () => {
  it('formats each unit and names a missing value', () => {
    expect(formatChartValue(12_000_000, 'bit_rate', '—')).toBe('12 Mbit/s');
    expect(formatChartValue(428646400, 'bytes', '—')).toBe('408.8 MB');
    expect(formatChartValue(4.6, 'count', '—')).toBe('5');
    expect(formatChartValue(90061, 'uptime', '—')).toBe('1d 1h');
    expect(formatChartValue(null, 'bytes', '—')).toBe('—');
    expect(formatChartValue(Number.NaN, 'count', '—')).toBe('—');
  });
});

describe('formatAxisTick', () => {
  it('uses the unit and hides fractional ticks where the unit has no fractions', () => {
    expect(formatAxisTick(20_000_000, 'bit_rate')).toBe('20 Mbit/s');
    expect(formatAxisTick(0, 'bit_rate')).toBe('0 bit/s');
    expect(formatAxisTick(0.2, 'bytes')).toBe('');
    expect(formatAxisTick(0, 'bytes')).toBe('0 B');
    expect(formatAxisTick(1536.5, 'bytes')).toBe('1.5 KB');
    expect(formatAxisTick(2, 'count')).toBe('2');
    expect(formatAxisTick(2.5, 'count')).toBe('');
    expect(formatAxisTick(0, 'uptime')).toBe('0m');
    expect(formatAxisTick(0.5, 'uptime')).toBe('');
    expect(formatAxisTick(7200, 'uptime')).toBe('2h');
  });
});

describe('valueAxisIncrs', () => {
  it('steps bytes in powers of two, so ticks print as round binary values', () => {
    const incrs = valueAxisIncrs('bytes') ?? [];
    for (const incr of incrs) expect(formatAxisTick(incr, 'bytes')).toMatch(/^\d+(\.0)? [KMG]?B$/);
    const step = 512 * 1024 ** 2;
    expect(incrs).toContain(step);
    expect([0, 1, 2, 3].map((i) => formatAxisTick(i * step, 'bytes'))).toEqual([
      '0 B',
      '512.0 MB',
      '1.0 GB',
      '1.5 GB',
    ]);
  });

  it('steps uptime in seconds below a minute, then whole minutes, hours and days', () => {
    const incrs = valueAxisIncrs('uptime') ?? [];
    expect(incrs.slice(0, 6)).toEqual([1, 2, 5, 10, 15, 30]);
    expect(
      incrs
        .slice(6)
        .map((incr) => formatAxisTick(incr, 'uptime'))
        .join(' '),
    ).toBe(
      '1m 2m 5m 10m 15m 30m 1h 2h 3h 6h 12h 1d 2d 3d 7d 14d 30d 60d 90d 180d 365d 730d 1825d 3650d 7300d 18250d 36500d',
    );
  });

  // uPlot draws no value ticks or gridlines when no step spans enough of the axis, and only the
  // zero tick when every step exceeds it.
  it('has a step as large as a multi-TiB day or a multi-year uptime', () => {
    expect(Math.max(...(valueAxisIncrs('bytes') ?? []))).toBeGreaterThanOrEqual(5.5 * 1024 ** 4);
    expect(Math.max(...(valueAxisIncrs('uptime') ?? []))).toBeGreaterThanOrEqual(5.5 * 365 * 86400);
  });

  // uPlot picks the smallest step at least 30 px apart; on a plot about 80 px tall one fits any
  // range only while each step is at most 2.5 times the previous one (a 4 s uptime: 2 s).
  it('starts at one and grows at most 2.5 times per step', () => {
    for (const unit of ['bytes', 'uptime'] as const) {
      const incrs = valueAxisIncrs(unit) ?? [];
      expect(incrs[0]).toBe(1);
      for (const [i, incr] of incrs.slice(1).entries()) {
        expect(incr / (incrs[i] ?? 0), `${unit} step ${incr}`).toBeLessThanOrEqual(2.5);
      }
    }
  });

  it('leaves bit rates and counts to the decimal steps of uPlot', () => {
    expect(valueAxisIncrs('bit_rate')).toBeUndefined();
    expect(valueAxisIncrs('count')).toBeUndefined();
  });
});

describe('axisTickLabels', () => {
  it('formats each split and leaves out a label that repeats the one below it', () => {
    expect(axisTickLabels([0, 15, 30, 45], 'uptime')).toEqual(['0m', '<1m', '', '']);
    expect(axisTickLabels([0, 1800, 3600], 'uptime')).toEqual(['0m', '30m', '1h']);
    expect(axisTickLabels([0, 1e6, 2e6], 'bit_rate')).toEqual(['0 bit/s', '1 Mbit/s', '2 Mbit/s']);
  });
});

describe('formatTimeTick', () => {
  it('prints 24-hour clock ticks for hours and short dates for days, never a zone name', () => {
    expect(formatTimeTick(local(10, 18, 0), 'hours')).toBe('00:00');
    expect(formatTimeTick(local(10, 18, 6), 'hours')).toBe('06:00');
    expect(formatTimeTick(local(10, 18, 14, 20), 'hours')).toBe('14:20');
    expect(formatTimeTick(local(10, 18), 'days')).toBe('Nov 18');
    const utcMidnight = Date.UTC(2026, 10, 18) / 1000;
    expect(formatTimeTick(utcMidnight, 'days', true)).toBe('Nov 18');
    expect(formatTimeTick(utcMidnight, 'days', true)).not.toContain('UTC');
  });
});

describe('formatReadoutTime', () => {
  it('prints the date for UTC days and date with time for buckets', () => {
    const utcMidnight = Date.UTC(2026, 10, 18) / 1000;
    expect(formatReadoutTime(utcMidnight, 'days', true)).toBe('Nov 18, 2026');
    expect(formatReadoutTime(local(10, 18, 14, 20), 'hours')).toBe('Nov 18, 14:20');
    expect(formatReadoutTime(local(10, 18, 0), 'days')).toBe('Nov 18, 00:00');
  });
});

describe('readoutAt', () => {
  const timestamps = [local(10, 18, 14), local(10, 18, 14, 10)];
  const data = [series('rx', [8_000_000, null]), series('tx', [1000, 2000])];

  it('formats the time and every series value at the index', () => {
    expect(readoutAt(timestamps, data, 1, 'bit_rate', 'hours', '—')).toEqual({
      index: 1,
      at: timestamps[1],
      timeLabel: 'Nov 18, 14:10',
      entries: [
        { id: 'rx', label: 'Down', tone: 'accent', value: null, formatted: '—' },
        { id: 'tx', label: 'Up', tone: 'ok', value: 2000, formatted: '2 kbit/s' },
      ],
    });
  });

  it('is null outside the data', () => {
    expect(readoutAt(timestamps, data, 2, 'bit_rate', 'hours', '—')).toBeNull();
    expect(readoutAt(timestamps, data, -1, 'bit_rate', 'hours', '—')).toBeNull();
  });
});

describe('stepIndex', () => {
  it('steps within the data and clamps at both ends', () => {
    expect(stepIndex(null, 5, 'ArrowLeft')).toBe(3);
    expect(stepIndex(2, 5, 'ArrowLeft')).toBe(1);
    expect(stepIndex(0, 5, 'ArrowLeft')).toBe(0);
    expect(stepIndex(null, 5, 'ArrowRight')).toBe(1);
    expect(stepIndex(2, 5, 'ArrowRight')).toBe(3);
    expect(stepIndex(4, 5, 'ArrowRight')).toBe(4);
    expect(stepIndex(3, 5, 'Home')).toBe(0);
    expect(stepIndex(0, 5, 'End')).toBe(4);
    expect(stepIndex(3, 5, 'Escape')).toBeNull();
    expect(stepIndex(3, 5, 'a')).toBe(3);
    expect(stepIndex(null, 5, 'Tab')).toBeNull();
    expect(stepIndex(2, 0, 'ArrowLeft')).toBeNull();
  });
});

describe('resolveChartColors', () => {
  it('reads the semantic tokens', () => {
    const tokens: Record<string, string> = {
      '--text': ' #111 ',
      '--text-muted': '#222',
      '--border': '#333',
      '--surface': '#444',
      '--accent': '#555',
      '--ok': '#666',
      '--info': '#777',
      '--warn': '#888',
    };
    expect(resolveChartColors({ getPropertyValue: (name) => tokens[name] ?? '' })).toEqual({
      text: '#111',
      textMuted: '#222',
      border: '#333',
      surface: '#444',
      series: { accent: '#555', ok: '#666', info: '#777', warn: '#888' },
    });
  });
});
